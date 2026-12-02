package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/wailsapp/wails/v3/pkg/application"

	"gitura/internal/ghapi"
	"gitura/internal/gitlocal"
	"gitura/internal/guide"
	"gitura/internal/logger"
	"gitura/internal/model"
)

// startGuides opens the guided review store and, on the window that serves agents, the MCP socket.
func (a *App) startGuides(ctx context.Context, sqlDB *sql.DB) {
	a.guides = guide.NewStore(sqlDB)
	a.guides.OnChange = func(id string) { a.emit("guide:updated", model.GuideUpdate{ReviewID: id}) }
	go a.guides.Follow(ctx, time.Second)
	if !a.serveMCP {
		return
	}
	path, err := guide.SocketPath()
	if err != nil {
		logger.L.Warn("guide: no socket path; agents can't connect", "err", err)
		return
	}
	ln, err := guide.Listen(path)
	if err != nil {
		logger.L.Warn("guide: can't listen; agents can't connect", "path", path, "err", err)
		return
	}
	logger.L.Info("guide: serving MCP", "path", path)
	go guide.Serve(ctx, ln, guide.NewMCPServer(a.guides, a.openGuide))
}

// openGuide brings the window forward and asks the frontend to show guided review id.
func (a *App) openGuide(id string) {
	a.guideOpen.Store(&id)
	if w, ok := mainWindow(); ok {
		w.UnMinimise()
		w.Show()
		w.Focus()
	}
	a.emit("guide:open")
}

// store returns the guided review store, or a "db:" error when the state database is unavailable.
func (a *App) store() (*guide.Store, error) {
	if a.guides == nil {
		return nil, fmt.Errorf("db: state database is not available")
	}
	return a.guides, nil
}

// TakeGuideOpen returns the guided review an agent or a launch asked to show, once; "" when none.
// "guide:open" is emitted when one is queued.
func (a *App) TakeGuideOpen() string {
	if id := a.guideOpen.Swap(nil); id != nil {
		return *id
	}
	return ""
}

// ListGuides returns every guided review, most recently changed first.
//
// Error prefix: "db:".
func (a *App) ListGuides() ([]model.GuideReviewSummary, error) {
	s, err := a.store()
	if err != nil {
		return nil, err
	}
	return s.List(a.ctx)
}

// GetGuide returns a guided review with its stops, verdicts and conversation.
//
// Error prefixes: "db:", "notfound:".
func (a *App) GetGuide(id string) (model.GuideReview, error) {
	s, err := a.store()
	if err != nil {
		return model.GuideReview{}, err
	}
	return s.Get(a.ctx, id)
}

// DeleteGuide removes a guided review.
//
// Error prefix: "db:".
func (a *App) DeleteGuide(id string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	return s.Delete(a.ctx, id)
}

// SetGuideVerdict records the reviewer's verdict ("", "approve", "comment", "request_changes" or
// "skip") and comment on a stop, with the head of its PR when that is the one loaded, so a post can
// tell when the PR moved on since.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) SetGuideVerdict(id, stopID, verdict, comment string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	r, err := s.Get(a.ctx, id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(r.Stops, func(st model.GuideStop) bool { return st.ID == stopID })
	if i < 0 {
		return fmt.Errorf("%w: stop %q", guide.ErrNotFound, stopID)
	}
	return s.SetVerdict(a.ctx, id, stopID, verdict, comment, a.loadedHead(r.Stops[i].PR))
}

// loadedHead returns the head SHA of PR ref when it is the loaded PR, else "".
func (a *App) loadedHead(ref string) string {
	owner, repo, number, err := guide.ParsePRRef(ref)
	if err != nil {
		return ""
	}
	a.prMu.Lock()
	defer a.prMu.Unlock()
	// Files not yet served for this head (a refresh reloading them, or that failed) still show the last head's diff.
	if !a.isLoadedPR(owner, repo, number) || a.prFilesCache == nil {
		return ""
	}
	return a.prCache.HeadSHA
}

// PostGuideMessage sends the reviewer's message to the agent, about stopID or, when "", the whole review.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) PostGuideMessage(id, stopID, body string) (model.GuideMessage, error) {
	s, err := a.store()
	if err != nil {
		return model.GuideMessage{}, err
	}
	return s.AddMessage(a.ctx, id, stopID, "user", body)
}

// ReportGuideInlineComments tells the agent about diff comments the reviewer left at a stop.
//
// Error prefixes: "db:", "notfound:".
func (a *App) ReportGuideInlineComments(id, stopID string, comments []model.GuideInlineComment) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	return s.AddInlineComments(a.ctx, id, stopID, comments)
}

// FinishGuide marks a guided review finished, which hands the reviewer's verdicts to the agent.
//
// Error prefixes: "db:", "notfound:".
func (a *App) FinishGuide(id string) (model.GuideReview, error) {
	s, err := a.store()
	if err != nil {
		return model.GuideReview{}, err
	}
	if err := s.Finish(a.ctx, id); err != nil {
		return model.GuideReview{}, err
	}
	return s.Get(a.ctx, id)
}

// ResolveGuideLocal returns the checkout a local stop reviews: its path when that exists here and, for a
// stop naming its repository, is a clone of it; else a clone of that repository found on this machine;
// "" when there is none, so the reviewer picks one.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) ResolveGuideLocal(id, stopID string) (string, error) {
	r, err := a.GetGuide(id)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(r.Stops, func(s model.GuideStop) bool { return s.ID == stopID })
	if i < 0 {
		return "", guide.ErrNotFound
	}
	l := r.Stops[i].Local
	if l == nil {
		return "", fmt.Errorf("validation: stop %q is not a local stop", stopID)
	}
	owner, repo, hasRepo := strings.Cut(l.Repo, "/")
	if l.Path != "" && isDir(l.Path) && (!hasRepo || a.isCloneOf(l.Path, owner, repo)) {
		return l.Path, nil
	}
	if hasRepo {
		return a.repoClone(owner, repo), nil
	}
	return "", nil
}

// isCloneOf reports whether dir's origin remote is owner/repo; a shared tour's path may name another
// repository on this machine.
func (a *App) isCloneOf(dir, owner, repo string) bool {
	o, r, err := gitlocal.OriginRepo(a.ctx, dir)
	return err == nil && strings.EqualFold(o, owner) && strings.EqualFold(r, repo)
}

// ImportGuideFile asks for a tour.json file and starts a guided review from it; "" when cancelled.
//
// Error prefixes: "db:", "validation:", "io:".
func (a *App) ImportGuideFile() (string, error) {
	dialog := application.Get().Dialog.OpenFile()
	if w, ok := mainWindow(); ok {
		dialog.AttachToWindow(w)
	}
	path, err := dialog.SetTitle("Open a guided review").AddFilter("Guided review tour", "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	return a.importGuide(path)
}

func (a *App) importGuide(path string) (string, error) {
	s, err := a.store()
	if err != nil {
		return "", err
	}
	tour, err := guide.ReadTourFile(path)
	if err != nil {
		return "", err
	}
	r, err := s.Create(a.ctx, tour, false)
	return r.ID, err
}

// SaveGuideFile asks where to save a guided review as a tour.json file others can open, with the
// reviewer's verdicts, comments and conversation when withResults is set; "" when cancelled.
//
// Error prefixes: "db:", "notfound:", "io:".
func (a *App) SaveGuideFile(id string, withResults bool) (string, error) {
	s, err := a.store()
	if err != nil {
		return "", err
	}
	tour, err := s.Export(a.ctx, id, withResults)
	if err != nil {
		return "", err
	}
	data, err := guide.MarshalTour(tour)
	if err != nil {
		return "", err
	}
	dialog := application.Get().Dialog.SaveFile()
	if w, ok := mainWindow(); ok {
		dialog.AttachToWindow(w)
	}
	path, err := dialog.SetFilename(guide.FileName(tour.Title)).AddFilter("Guided review tour", "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	return path, nil
}

// PublishGuideReview posts one PR's verdict from a guided review to GitHub as a review and returns its
// URL. Approving or requesting changes on the reviewer's own PR is posted as a comment instead, since
// GitHub refuses those. It refuses when the PR's head moved on since a verdict on it was recorded.
//
// Error prefixes: "auth:", "db:", "notfound:", "validation:", "github:".
func (a *App) PublishGuideReview(id string, choice model.GuidePublishChoice) (string, error) {
	s, err := a.store()
	if err != nil {
		return "", err
	}
	a.publishMu.Lock()
	defer a.publishMu.Unlock()
	t, err := checkPublish(a.ctx, s, id, choice)
	if err != nil {
		return "", err
	}
	if a.ghClient == nil {
		return "", fmt.Errorf("auth: not authenticated")
	}
	req, err := a.reviewRequest(s, id, t, choice)
	if err != nil {
		return "", err
	}
	review, err := a.postOnce(postKey(id, t), t, req)
	if err != nil {
		return "", fmt.Errorf("github: post review on %s: %w", choice.PR, err)
	}
	url := review.GetHTMLURL()
	// GitHub has the review either way; failing here would invite a second, duplicate post.
	if err := s.AddPublished(a.ctx, id, []string{url}); err != nil {
		logger.L.Warn("guide: posted review not recorded", "url", url, "err", err)
	}
	return url, nil
}

// publishTarget is the PR a publish choice names, with the review's stops.
type publishTarget struct {
	owner, repo string
	number      int
	stops       []model.GuideStop
}

// checkPublish validates choice and returns its PR, refusing one the review already posted to.
func checkPublish(ctx context.Context, s *guide.Store, id string, choice model.GuidePublishChoice) (publishTarget, error) {
	owner, repo, number, err := guide.ParsePRRef(choice.PR)
	if err != nil {
		return publishTarget{}, err
	}
	if !slices.Contains([]string{"APPROVE", "COMMENT", "REQUEST_CHANGES"}, choice.Verdict) {
		return publishTarget{}, fmt.Errorf("validation: verdict %q must be APPROVE, COMMENT or REQUEST_CHANGES", choice.Verdict)
	}
	if choice.Verdict != "APPROVE" && strings.TrimSpace(choice.Body) == "" {
		return publishTarget{}, fmt.Errorf("validation: a %s review needs a comment", strings.ToLower(choice.Verdict))
	}
	r, err := s.Get(ctx, id)
	if err != nil {
		return publishTarget{}, err
	}
	stopPRs := make([]string, 0, len(r.Stops))
	for _, st := range r.Stops {
		stopPRs = append(stopPRs, st.PR)
	}
	if findPR(stopPRs, owner, repo, number) == "" {
		return publishTarget{}, fmt.Errorf("validation: %s is not a PR in this review", choice.PR)
	}
	if u := findPR(r.Published, owner, repo, number); u != "" {
		return publishTarget{}, fmt.Errorf("validation: this review already posted to %s: %s", choice.PR, u)
	}
	return publishTarget{owner, repo, number, r.Stops}, nil
}

// reviewRequest builds the GitHub review for choice at the PR's current head, refusing when a verdict on
// the PR was recorded at another head, so an approval never covers code the reviewer didn't see.
func (a *App) reviewRequest(s *guide.Store, id string, t publishTarget, choice model.GuidePublishChoice) (*github.PullRequestReviewRequest, error) {
	pr, err := ghapi.FetchPR(a.ctx, a.ghClient, t.owner, t.repo, t.number)
	if err != nil {
		return nil, err
	}
	shas, err := s.ReviewedSHAs(a.ctx, id)
	if err != nil {
		return nil, err
	}
	if title := staleStop(t, shas, pr.HeadSHA); title != "" {
		return nil, fmt.Errorf("validation: %s changed since your verdict on %q; refresh the PR on that stop, check its files, then record its verdict again", choice.PR, title)
	}
	verdict, err := a.publishableVerdict(pr.AuthorLogin, choice.Verdict)
	if err != nil {
		return nil, err
	}
	if verdict == "COMMENT" && strings.TrimSpace(choice.Body) == "" {
		return nil, fmt.Errorf("validation: a review on your own PR needs a comment, since GitHub refuses its author an approval")
	}
	head, body := pr.HeadSHA, choice.Body
	return &github.PullRequestReviewRequest{CommitID: &head, Body: &body, Event: &verdict}, nil
}

// staleStop returns the title of a decided stop on t's PR whose verdict was recorded at another head
// than head, or "". One recorded without a known head, like results a shared tour carried, counts too.
func staleStop(t publishTarget, shas map[string]string, head string) string {
	for _, st := range t.stops {
		if st.Verdict == "" || st.Verdict == "skip" || findPR([]string{st.PR}, t.owner, t.repo, t.number) == "" {
			continue
		}
		if shas[st.ID] != head {
			return st.Title
		}
	}
	return ""
}

// postKey names a guide's PR in failedPosts.
func postKey(id string, t publishTarget) string {
	return id + "\x00" + strings.ToLower(fmt.Sprintf("%s/%s#%d", t.owner, t.repo, t.number))
}

// failedPost is a post that failed but may have reached GitHub anyway.
type failedPost struct {
	start time.Time
	req   *github.PullRequestReviewRequest
}

// postOnce posts req, unless an earlier failed post under key reached GitHub after all: then it returns
// that review. A lookup that fails returns its error rather than risk a second post.
func (a *App) postOnce(key string, t publishTarget, req *github.PullRequestReviewRequest) (*github.PullRequestReview, error) {
	a.prMu.Lock()
	defer a.prMu.Unlock()
	if f, ok := a.failedPosts[key]; ok {
		// Look for what was sent then: the reviewer may have edited the body since.
		r, err := a.postedReview(t.owner, t.repo, t.number, f.req, f.start)
		if err != nil {
			return nil, fmt.Errorf("check whether the last attempt went through: %w", err)
		}
		if r != nil {
			delete(a.failedPosts, key)
			return r, nil
		}
	}
	start := time.Now()
	r, err := a.createReview(t.owner, t.repo, t.number, req)
	if err != nil {
		if a.failedPosts == nil {
			a.failedPosts = map[string]failedPost{}
		}
		a.failedPosts[key] = failedPost{start, req}
		return nil, err
	}
	delete(a.failedPosts, key)
	return r, nil
}

// findPR returns the PR reference or URL among refs that is on owner/repo#number, or "".
func findPR(refs []string, owner, repo string, number int) string {
	for _, u := range refs {
		if o, r, n, err := guide.ParsePRRef(u); err == nil && strings.EqualFold(o, owner) && strings.EqualFold(r, repo) && n == number {
			return u
		}
	}
	return ""
}

// publishableVerdict is verdict, or COMMENT when the viewer is the PR's author and verdict is one
// GitHub refuses its author.
func (a *App) publishableVerdict(author, verdict string) (string, error) {
	if verdict == "COMMENT" {
		return verdict, nil
	}
	login, err := a.viewerLogin()
	if err != nil {
		return "", err
	}
	if strings.EqualFold(author, login) {
		return "COMMENT", nil
	}
	return verdict, nil
}
