package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/wailsapp/wails/v3/pkg/application"

	"app/internal/agentsock"
	"app/internal/fsutil"
	"app/internal/ghapi"
	"app/internal/gitlocal"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/logger"
	"app/internal/model"
	"app/internal/review"
	"app/models"
)

// serveAgents serves the MCP socket on the window that serves agents, once the local user's stores are open.
func (a *App) serveAgents(ctx context.Context) {
	if !a.serveMCP || a.guides == nil {
		return
	}
	path, err := agentsock.SocketPath()
	if err != nil {
		logger.L.Warn("guide: no socket path; agents can't connect", "err", err)
		return
	}
	ln, err := agentsock.Listen(path)
	if err != nil {
		logger.L.Warn("guide: can't listen; agents can't connect", "path", path, "err", err)
		return
	}
	logger.L.Info("guide: serving MCP", "path", path)
	go agentsock.Serve(ctx, ln, a.newMCPServer(a.openGuide, a.openGrill))
}

// startLocal opens the local user's inbox, guided reviews, design grills and reply proposals, following what `gitura inbox`,
// agents served while the window was closed and other windows write. a.ctx must carry the Laravel application.
func (a *App) startLocal() error {
	u, err := models.LocalUser(a.ctx)
	if err != nil {
		return err
	}
	a.openInbox(u.ID)
	a.inbox.Follow(a.ctx, time.Second)
	a.openGuides(u.ID)
	a.guides.Follow(a.ctx, time.Second)
	a.openGrills(u.ID)
	a.grills.Follow(a.ctx, time.Second)
	a.openProposals(u.ID)
	// The local user can sign in to one GitHub account after another; a server user has just the one.
	a.proposals.Account = func() string { return strings.ToLower(a.knownLogin()) }
	a.proposals.Follow(a.ctx, time.Second)
	return nil
}

// openInbox opens user's inbox as the one a serves.
func (a *App) openInbox(user int64) {
	a.user = user
	a.inbox = inbox.NewStore(user)
	a.inbox.OnChange = func(id string) { a.emit("inbox:updated", model.InboxUpdate{ItemID: id}) }
	a.inbox.OnNotice = a.agentNotice
}

// openGuides opens user's guided reviews as the ones a serves.
func (a *App) openGuides(user int64) {
	a.guides = guide.NewStore(user)
	a.guides.OnChange = func(id string) { a.emit("guide:updated", model.GuideUpdate{ReviewID: id}) }
	a.guides.OnNotice = a.agentNotice
}

// openGuide brings the window forward and asks the frontend to show guided review id.
func (a *App) openGuide(id string) {
	a.guideOpen.Store(&id)
	raiseWindow()
	a.emit("guide:open")
}

// store returns the guided review store, or a "db:" error when the local user couldn't be loaded.
func (a *App) store() (*guide.Store, error) {
	if a.guides == nil {
		return nil, fmt.Errorf("db: guided reviews are not available")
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
	if srv := a.server(); srv != nil {
		var r model.GuideReview
		err := srv.Call(a.ctx, http.MethodGet, "/guides/"+url.PathEscape(id), nil, &r)
		return r, err
	}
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
// "skip") and comment on a stop, with headSHA, the PR head of the diff the reviewer saw ("" when
// unknown), so a post can tell when the PR moved on since.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) SetGuideVerdict(id, stopID, verdict, comment, headSHA string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	if headSHA != "" && !shaPattern.MatchString(headSHA) {
		return fmt.Errorf("validation: head %q is not a commit SHA", headSHA)
	}
	return s.SetVerdict(a.ctx, id, stopID, verdict, comment, headSHA)
}

var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// SetGuideComment records the reviewer's comment on a stop, keeping the verdict the store holds, which
// another window may have changed since this one loaded it.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) SetGuideComment(id, stopID, comment string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	return s.SetComment(a.ctx, id, stopID, comment)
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
// "" when there is none, so the reviewer picks one. A tour loaded from a file never opens its own paths:
// git runs hooks and helpers a checkout configures, and whoever wrote the tour chose them.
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
	return a.checkoutOf(*l, !r.Imported), nil
}

// checkoutOf returns l's checkout on this machine: its own path when usePath allows it and it holds l's
// repository (when it names one), else a known clone that still holds that repository, else "".
func (a *App) checkoutOf(l model.GuideLocalTarget, usePath bool) string {
	owner, repo, hasRepo := strings.Cut(l.Repo, "/")
	if usePath && l.Path != "" && fsutil.IsDir(l.Path) && (!hasRepo || a.isCloneOf(l.Path, owner, repo)) {
		return l.Path
	}
	if !hasRepo {
		return ""
	}
	// A path saved for the repository may since hold another one.
	if c := a.repoClone(owner, repo); c != "" && a.isCloneOf(c, owner, repo) {
		return c
	}
	return ""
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
	tour, err := guide.ReadTourFile(path)
	if err != nil {
		return "", err
	}
	return a.createImported(tour)
}

// ImportGuide starts a guided review from the content of a tour.json file, for a browser that
// can't hand ImportGuideFile a path.
//
// Error prefixes: "db:", "validation:".
func (a *App) ImportGuide(content string) (string, error) {
	tour, err := guide.ParseTour([]byte(content))
	if err != nil {
		return "", err
	}
	return a.createImported(tour)
}

func (a *App) createImported(tour model.GuideTour) (string, error) {
	if srv := a.server(); srv != nil {
		content, err := guide.MarshalTour(tour)
		if err != nil {
			return "", err
		}
		var id string
		err = srv.Call(a.ctx, http.MethodPost, "/guides", map[string]string{"content": string(content)}, &id)
		return id, err
	}
	s, err := a.store()
	if err != nil {
		return "", err
	}
	r, err := s.Create(a.ctx, tour, false, true)
	return r.ID, err
}

// ExportGuide returns a guided review as the tour.json file SaveGuideFile writes, for a browser to
// download.
//
// Error prefixes: "db:", "notfound:".
func (a *App) ExportGuide(id string, withResults bool) (model.GuideTourFile, error) {
	if srv := a.server(); srv != nil {
		var f model.GuideTourFile
		path := fmt.Sprintf("/guides/%s/export?with_results=%t", url.PathEscape(id), withResults)
		err := srv.Call(a.ctx, http.MethodGet, path, nil, &f)
		return f, err
	}
	s, err := a.store()
	if err != nil {
		return model.GuideTourFile{}, err
	}
	tour, err := s.Export(a.ctx, id, withResults)
	if err != nil {
		return model.GuideTourFile{}, err
	}
	data, err := guide.MarshalTour(tour)
	if err != nil {
		return model.GuideTourFile{}, err
	}
	return model.GuideTourFile{Name: guide.FileName(tour.Title), Content: string(data)}, nil
}

// SaveGuideFile asks where to save a guided review as a tour.json file others can open, with the
// reviewer's verdicts, comments and conversation when withResults is set; "" when cancelled.
//
// Error prefixes: "db:", "notfound:", "io:".
func (a *App) SaveGuideFile(id string, withResults bool) (string, error) {
	f, err := a.ExportGuide(id, withResults)
	if err != nil {
		return "", err
	}
	dialog := application.Get().Dialog.SaveFile()
	if w, ok := mainWindow(); ok {
		dialog.AttachToWindow(w)
	}
	path, err := dialog.SetFilename(f.Name).AddFilter("Guided review tour", "*.json").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := writePrivate(path, []byte(f.Content)); err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	return path, nil
}

// writePrivate replaces path with data readable by the owner only. os.WriteFile would keep an existing
// file's mode, leaving a tour saved with results over a shared one readable by others.
func writePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tour-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// CreateTemp already makes it 0600; the umask can't widen that.
	return os.Rename(f.Name(), path)
}

// PublishGuideReview posts one PR's verdict from a guided review to GitHub as a review and returns its
// URL. It refuses when the PR's head moved on since a verdict on it was recorded, and when choice.Effective
// (or, unset, choice.Verdict) isn't what GitHub would receive; see GuideEffectiveVerdict.
//
// Error prefixes: "auth:", "db:", "notfound:", "validation:", "github:".
func (a *App) PublishGuideReview(id string, choice model.GuidePublishChoice) (string, error) {
	s, err := a.store()
	if err != nil {
		return "", err
	}
	a.publishMu.Lock()
	defer a.publishMu.Unlock()
	if url, err := a.recordReceipt(s, id, choice.PR); url != "" || err != nil {
		return url, err
	}
	t, err := checkPublish(a.ctx, s, id, choice)
	if err != nil {
		return "", err
	}
	if a.github() == nil {
		return "", fmt.Errorf("auth: not authenticated")
	}
	req, err := a.reviewRequest(s, id, t, choice)
	if err != nil {
		return "", err
	}
	posted, err := a.postOnce(s, id, t, req, choice.Force)
	if errors.Is(err, errUnconfirmed) || errors.Is(err, errUnrecorded) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("github: post review on %s: %w", choice.PR, err)
	}
	return posted.GetHTMLURL(), nil
}

// publishTarget is the PR a publish choice names, with the review's stops and the summary's verdict.
type publishTarget struct {
	owner, repo string
	number      int
	stops       []model.GuideStop
	verdict     string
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
	if err := guide.CheckPost(r.Stops, nil, choice.PR, choice.Verdict, ""); err != nil {
		return publishTarget{}, err
	}
	return publishTarget{owner, repo, number, r.Stops, choice.Verdict}, nil
}

// reviewRequest builds the GitHub review for choice at the PR's current head, refusing when a verdict on
// the PR was recorded at another head, so an approval never covers code the reviewer didn't see.
func (a *App) reviewRequest(s *guide.Store, id string, t publishTarget, choice model.GuidePublishChoice) (*github.PullRequestReviewRequest, error) {
	pr, err := ghapi.FetchPR(a.ctx, a.github(), t.owner, t.repo, t.number)
	if err != nil {
		return nil, err
	}
	shas, err := s.ReviewedSHAs(a.ctx, id)
	if err != nil {
		return nil, err
	}
	if err := guide.CheckPost(t.stops, shas, choice.PR, choice.Verdict, pr.HeadSHA); err != nil {
		return nil, err
	}
	verdict, err := a.publishableVerdict(pr.AuthorLogin, choice.Verdict)
	if err != nil {
		return nil, err
	}
	if shown := cmp.Or(choice.Effective, choice.Verdict); shown != verdict {
		return nil, fmt.Errorf("validation: GitHub would receive %s on %s, not %s; review the summary again", verdict, choice.PR, shown)
	}
	if verdict == "COMMENT" && strings.TrimSpace(choice.Body) == "" {
		return nil, fmt.Errorf("validation: a review on your own PR needs a comment, since GitHub refuses its author an approval")
	}
	head, body := pr.HeadSHA, choice.Body
	return &github.PullRequestReviewRequest{CommitID: &head, Body: &body, Event: &verdict}, nil
}

// prKey is t's PR as guide_post keys it.
func prKey(t publishTarget) string {
	return strings.ToLower(fmt.Sprintf("%s/%s#%d", t.owner, t.repo, t.number))
}

// postSendTimeout bounds a post's create request; it must stay under guide.PostClaimTTL, so another window
// can only take a claim over once its send can no longer land.
const postSendTimeout = guide.PostClaimTTL * 3 / 4

// errUnrecorded reports a post GitHub confirmed that the store couldn't record; postReceipts keeps it.
var errUnrecorded = errors.New("db: posted to GitHub but couldn't record it; press Post again to record it")

// recordReceipt records the post to pr that GitHub confirmed but an earlier publish failed to record, and
// returns its URL; "" when there is none. Callers hold publishMu.
func (a *App) recordReceipt(s *guide.Store, id, pr string) (string, error) {
	owner, repo, number, err := guide.ParsePRRef(pr)
	if err != nil {
		return "", nil
	}
	key := prKey(publishTarget{owner: owner, repo: repo, number: number})
	k := receiptKey(id, key)
	url := a.postReceipts[k]
	if url == "" {
		return "", nil
	}
	if err := s.CompletePost(a.ctx, id, key, "", url); err != nil {
		return "", fmt.Errorf("%w: %w", errUnrecorded, err)
	}
	delete(a.postReceipts, k)
	return url, nil
}

func receiptKey(id, pr string) string { return id + " " + pr }

// errUnconfirmed refuses a post while an earlier one's outcome is unknown and no lookup finds it.
var errUnconfirmed = errors.New("conflict: couldn't confirm whether an earlier post reached GitHub; check the PR on GitHub, then choose Post anyway")

// postOnce posts req under a claim on t's PR in review id, unless an earlier attempt there, from this
// window, another or before a restart, reached GitHub after all: then it returns that review. A lookup
// that fails returns its error rather than risk a second post, and so does an earlier attempt that got no
// answer and no lookup finds, unless force: GitHub may have taken it without listing it yet.
func (a *App) postOnce(s *guide.Store, id string, t publishTarget, req *github.PullRequestReviewRequest, force bool) (*github.PullRequestReview, error) {
	key := prKey(t)
	token, prior, unknown, err := s.ClaimPost(a.ctx, id, key)
	if err != nil {
		return nil, err
	}
	var posted *github.PullRequestReview
	began := false
	err = a.Reviews().With(model.PRID{Owner: t.owner, Repo: t.repo, Number: t.number}, func(engine *review.Session) error {
		began = true
		posted, err = engine.WithPoster(func(p review.Poster) (*github.PullRequestReview, error) {
			return a.postClaimed(p, s, id, key, token, t, req, prior, unknown && !force)
		})
		return err
	})
	if err == nil || errors.Is(err, errUnrecorded) {
		a.watch().Poke(model.PRID{Owner: t.owner, Repo: t.repo, Number: t.number})
	}
	if !began {
		if eerr := s.EndPost(a.ctx, id, key, token, false); eerr != nil {
			logger.L.Warn("guide: post claim not released", "pr", key, "err", eerr)
		}
	}
	return posted, err
}

// postClaimed is postOnce's post under claim token, through p; prior are the earlier attempts to look for first, and
// unsettled refuses to send when one of them can't be ruled out.
func (a *App) postClaimed(p review.Poster, s *guide.Store, id, key, token string, t publishTarget, req *github.PullRequestReviewRequest, prior []guide.PostAttempt, unsettled bool) (*github.PullRequestReview, error) {
	r, err := a.findAttempt(p, t, prior)
	sent := false
	switch {
	case err != nil || r != nil:
	case unsettled:
		err = errUnconfirmed
	default:
		r, sent, err = a.sendAttempt(p, s, id, key, token, t, req)
	}
	if err == nil {
		// GitHub has the review either way: keep it, so the next press records it rather than posting again.
		if cerr := s.CompletePost(a.ctx, id, key, token, r.GetHTMLURL()); cerr != nil {
			logger.L.Warn("guide: posted review not recorded", "url", r.GetHTMLURL(), "err", cerr)
			if a.postReceipts == nil {
				a.postReceipts = map[string]string{}
			}
			a.postReceipts[receiptKey(id, key)] = r.GetHTMLURL()
			return r, fmt.Errorf("%w: %w", errUnrecorded, cerr)
		}
		return r, nil
	}
	if eerr := s.EndPost(a.ctx, id, key, token, unconfirmed(err, sent)); eerr != nil {
		logger.L.Warn("guide: post claim not released", "pr", key, "err", eerr)
	}
	return r, err
}

// unconfirmed reports whether a send that ended with err may still have reached GitHub: one that got no
// definite refusal.
func unconfirmed(err error, sent bool) bool {
	if err == nil || !sent || errors.Is(err, review.ErrSignedOut) {
		return false
	}
	var er *github.ErrorResponse
	if errors.As(err, &er) && er.Response != nil {
		return er.Response.StatusCode >= http.StatusInternalServerError
	}
	var rl *github.RateLimitError
	var ab *github.AbuseRateLimitError
	return !errors.As(err, &rl) && !errors.As(err, &ab)
}

// findAttempt returns the review one of prior posted, or nil when none reached GitHub. It looks for what
// was sent then, since the reviewer may have edited the body since.
func (a *App) findAttempt(p review.Poster, t publishTarget, prior []guide.PostAttempt) (*github.PullRequestReview, error) {
	// Bounded like the send: a stalled lookup would otherwise hold the review's lock, blocking PR and checkout loads.
	ctx, cancel := context.WithTimeout(a.ctx, postSendTimeout)
	defer cancel()
	for _, attempt := range prior {
		req := &github.PullRequestReviewRequest{Event: &attempt.Event, Body: &attempt.Body, CommitID: &attempt.CommitID}
		r, err := p.PostedReview(ctx, t.owner, t.repo, t.number, req, attempt.StartedAt)
		if err != nil {
			return nil, fmt.Errorf("check whether an earlier attempt went through: %w", err)
		}
		if r != nil {
			return r, nil
		}
	}
	return nil, nil
}

// sendAttempt records req as an attempt under token's claim, which refuses when another window took it
// over meanwhile, then posts it through p; sent reports whether it reached the point of sending.
func (a *App) sendAttempt(p review.Poster, s *guide.Store, id, key, token string, t publishTarget, req *github.PullRequestReviewRequest) (*github.PullRequestReview, bool, error) {
	attempt := guide.PostAttempt{StartedAt: time.Now(), Event: req.GetEvent(), Body: req.GetBody(), CommitID: req.GetCommitID()}
	if err := s.AddPostAttempt(a.ctx, id, key, token, t.verdict, attempt); err != nil {
		return nil, false, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, postSendTimeout)
	defer cancel()
	r, err := p.CreateReview(ctx, t.owner, t.repo, t.number, req)
	return r, true, err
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

// GuideEffectiveVerdict returns the review action GitHub would receive for verdict on pr: verdict itself,
// or COMMENT when the viewer authored pr and verdict is APPROVE or REQUEST_CHANGES, which GitHub refuses
// a PR's author.
//
// Error prefixes: "validation:", "auth:", "notfound:", "github:".
func (a *App) GuideEffectiveVerdict(pr, verdict string) (string, error) {
	owner, repo, number, err := guide.ParsePRRef(pr)
	if err != nil {
		return "", err
	}
	if !slices.Contains([]string{"APPROVE", "COMMENT", "REQUEST_CHANGES"}, verdict) {
		return "", fmt.Errorf("validation: verdict %q must be APPROVE, COMMENT or REQUEST_CHANGES", verdict)
	}
	if verdict == "COMMENT" {
		return verdict, nil
	}
	if a.github() == nil {
		return "", fmt.Errorf("auth: not authenticated")
	}
	p, err := ghapi.FetchPR(a.ctx, a.github(), owner, repo, number)
	if err != nil {
		return "", err
	}
	return a.publishableVerdict(p.AuthorLogin, verdict)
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
