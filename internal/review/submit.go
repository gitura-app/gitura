package review

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// SubmitReview submits all pending draft comments as a single review.
// A pending review synced from GitHub is edited in place to hold the drafts, then submitted; one gitura left
// half-built is deleted first, as GitHub allows one pending review per user.
// Drafts on submodule files go first, as one review per submodule PR that has their lines in its
// diff, or as single comments there, unless req.Submodules folds them; the rest are quoted in the
// review body. A retry after a failure does not repost the submodule reviews or comments that went through.
// Every check, and every lookup of what an earlier attempt sent, runs before anything is written.
// Side effect: clears pendingReviewID and pendingComments on success.
// Error prefix: "auth:" — no client; "notfound:" — PR absent; "validation:" — bad verdict or
// submodule choice, or an empty review; "conflict:" — a submodule PR closed or moved on since it was
// loaded, a choice differs from that of an earlier attempt that may have reached GitHub, or the synced
// review changed on GitHub (its changes are then merged into the drafts); "github:" — API error.
func (s *Session) SubmitReview(req model.ReviewSubmitRequest) (model.ReviewSubmitResult, error) {
	res, err := s.submitReview(req)
	if err == nil {
		s.changed()
	}
	return res, err
}

func (s *Session) submitReview(req model.ReviewSubmitRequest) (model.ReviewSubmitResult, error) {
	if err := s.lockLoaded(); err != nil {
		return model.ReviewSubmitResult{}, err
	}
	defer s.prMu.Unlock()
	parentURL, quoted, err := s.prepareSubmit(req)
	if err != nil {
		return model.ReviewSubmitResult{}, err
	}
	if parentURL != "" {
		return s.reconciledParent(parentURL, quoted)
	}

	// A half-built or still-pending review is recreated below from the local comments; GitHub allows one
	// pending review per user, so it has to go first. A synced review is edited in place instead.
	if err := s.dropPendingReview(); err != nil {
		return model.ReviewSubmitResult{}, err
	}
	if err := s.postSubmoduleReviews(req.Submodules); err != nil {
		return model.ReviewSubmitResult{}, err
	}

	comments, folded := s.splitSubmoduleDrafts()
	result := model.ReviewSubmitResult{SubmoduleReviewURLs: s.subReviewURLs, SubmoduleCommentURLs: s.subCommentURLs, FoldedComments: len(folded)}
	body := withFolded(req.Body, folded)
	if s.onlySubmoduleReviews(comments, body, req.Verdict) {
		if err := s.dropSyncedReview(); err != nil {
			return model.ReviewSubmitResult{}, err
		}
		s.resetDrafts()
		return result, nil
	}
	review, err := s.submitParentReview(model.ReviewSubmitRequest{Verdict: req.Verdict, Body: body}, comments)
	// The body quotes the folded drafts, so they go with the review.
	s.settle(s.pendingComments, err, model.InFlightReviewDTO{Verdict: req.Verdict, Body: req.Body}, nil)
	if s.parentAttempt != nil {
		s.parentAttempt.folded = len(folded)
	}
	if err != nil {
		return model.ReviewSubmitResult{}, fmt.Errorf("github: submit review: %w", err)
	}

	s.resetDrafts()
	logger.L.Info("SubmitReview complete", "review_id", review.GetID(), "verdict", req.Verdict, "folded", len(folded))
	result.ReviewID, result.HTMLURL = review.GetID(), review.GetHTMLURL()
	return result, nil
}

// dropSyncedReview deletes the synced review, if any, once every comment of it was deleted here and nothing is
// left in it to submit. Callers hold prMu.
func (s *Session) dropSyncedReview() error {
	if s.synced == nil {
		return nil
	}
	return s.deletePendingReview(s.prOwner, s.prRepo, s.prNumber, s.synced.id)
}

// prepareSubmit checks req, settles earlier uncertain sends, then checks what is left to send, all without
// writing; parentURL is set when an earlier attempt at the loaded PR's review turned out to have gone through,
// folded to the submodule drafts its text quoted.
func (s *Session) prepareSubmit(req model.ReviewSubmitRequest) (parentURL string, folded int, err error) {
	if err := s.loadPRFiles(); err != nil {
		return "", 0, err
	}
	if err := s.checkSubmit(req); err != nil {
		return "", 0, err
	}
	if parentURL, folded, err = s.reconcileUncertain(); err != nil || parentURL != "" {
		return parentURL, folded, err
	}
	if err := s.refreshSynced(); err != nil {
		return "", 0, err
	}
	if err := s.revalidateTargets(req.Submodules); err != nil {
		return "", 0, err
	}
	return "", 0, s.checkParentReview(req)
}

// reconciledParent ends a submit whose earlier attempt at the loaded PR's review, at url, turned out to have
// gone through, quoting folded submodule drafts; drafts added since stay pending for another submit.
func (s *Session) reconciledParent(url string, folded int) (model.ReviewSubmitResult, error) {
	if n := len(s.pendingComments); n > 0 {
		if s.synced != nil {
			// The synced review went with that submit, so what is left goes as a new review.
			s.unlinkSynced(nil)
		}
		return model.ReviewSubmitResult{}, fmt.Errorf("conflict: your earlier review did go through (%s); the %d comments added since are still pending, submit again to post them", url, n)
	}
	result := model.ReviewSubmitResult{HTMLURL: url, SubmoduleReviewURLs: s.subReviewURLs, SubmoduleCommentURLs: s.subCommentURLs, FoldedComments: folded}
	s.resetDrafts()
	return result, nil
}

// checkSubmit rejects req's verdict and submodule choices, and choices made on routing other than the drafts' now.
func (s *Session) checkSubmit(req model.ReviewSubmitRequest) error {
	if !slices.Contains(reviewVerdicts, req.Verdict) {
		return fmt.Errorf("validation: unknown verdict %q", req.Verdict)
	}
	// Another tab may have loaded, and commented on, a later commit than the one the user looked at. Comments pin the
	// review to the commit they were written on, which can only be older than the loaded head.
	if req.HeadSHA != "" && req.HeadSHA != s.prCache.HeadSHA && req.HeadSHA != s.reviewCommitSHA() {
		return fmt.Errorf("conflict: the pull request changed since you opened it; refresh to see its latest commits, then submit again")
	}
	if err := s.checkSubmoduleChoices(req.Submodules); err != nil {
		return err
	}
	if err := s.checkFrozen(req); err != nil {
		return err
	}
	return s.checkRouting(req.Submodules)
}

// revalidateTargets reads again each submodule PR drafts are about to go to. One closed or moved on since is
// dropped, so its drafts fold, and one retargeted has its files read again; either fails the submit before
// anything is sent when it changes which drafts go there, as SubmoduleDrafts counted them, or when a pending
// review of ours is left there, which is deleted first.
func (s *Session) revalidateTargets(choices []model.SubmoduleReviewChoice) error {
	for _, g := range s.submoduleDraftGroups() {
		if choiceFor(choices, g.sub.path).Mode == "fold" {
			continue
		}
		sub := g.sub
		pr, before := orphanReview{sub.Owner, sub.Repo, sub.pr.GetNumber(), 0}, s.routing(sub)
		base := sub.pr.GetBase().GetSHA()
		if _, err := s.revalidateSubmodulePR(sub, false); err != nil {
			return err
		}
		var had bool
		var derr error
		if sub.prName() == "" || sub.pr.GetBase().GetSHA() != base {
			had, derr = s.dropOrphansOn(pr)
		}
		if had || !slices.Equal(before, s.routing(sub)) {
			return targetConflict(pr, sub.path, derr)
		}
	}
	return nil
}

func targetConflict(pr orphanReview, path string, derr error) error {
	msg := fmt.Sprintf("conflict: %s/%s#%d is closed, retargeted or no longer at the commit submodule %s is bumped to; nothing was sent, check where its comments go and submit again", pr.owner, pr.repo, pr.number, path)
	if derr != nil {
		msg += fmt.Sprintf(" (your unpublished pending review there could not be deleted, the next submit or discard tries again: %v)", derr)
	}
	return errors.New(msg)
}

// dropOrphansOn deletes the orphans on pr's pull request, keeping those it fails to delete; had reports
// whether there were any.
func (s *Session) dropOrphansOn(pr orphanReview) (had bool, err error) {
	var kept []orphanReview
	for _, o := range s.orphans {
		if o.owner != pr.owner || o.repo != pr.repo || o.number != pr.number {
			kept = append(kept, o)
			continue
		}
		had = true
		if derr := s.deletePendingReview(o.owner, o.repo, o.number, o.id); derr != nil {
			kept, err = append(kept, o), derr
		}
	}
	s.orphans = kept
	return had, err
}

// routing says, for each pending draft on a file of sub, whether it can go to sub's PR.
func (s *Session) routing(sub *prSubmodule) []bool {
	var r []bool
	for _, d := range s.pendingComments {
		if d.Submodule == sub.path {
			r = append(r, s.canGoToSubmodulePR(d))
		}
	}
	return r
}

// checkParentReview rejects req when, with its drafts routed to submodule PRs as req says, the review left
// for the loaded PR would be empty yet still sent: GitHub refuses an empty Request changes or Comment review.
func (s *Session) checkParentReview(req model.ReviewSubmitRequest) error {
	if strings.TrimSpace(req.Body) != "" || req.Verdict == "APPROVE" {
		return nil
	}
	posted := len(s.subReviewURLs)+len(s.subCommentURLs) > 0
	for _, d := range s.pendingComments {
		if d.Submodule == "" || !s.canGoToSubmodulePR(d) || choiceFor(req.Submodules, d.Submodule).Mode == "fold" {
			return nil
		}
		posted = true
	}
	switch {
	case req.Verdict == "REQUEST_CHANGES":
		return fmt.Errorf("validation: requesting changes needs a message or a comment on this pull request")
	case !posted:
		return fmt.Errorf("validation: the review is empty; add a message or a comment")
	}
	return nil
}

// splitSubmoduleDrafts splits the pending drafts into those for the loaded PR and those on submodule files.
func (s *Session) splitSubmoduleDrafts() (comments, folded []model.DraftCommentDTO) {
	for _, c := range s.pendingComments {
		if c.Submodule != "" {
			folded = append(folded, c)
		} else {
			comments = append(comments, c)
		}
	}
	return comments, folded
}

// onlySubmoduleReviews reports whether the submodule reviews said everything: GitHub rejects an empty COMMENT review.
func (s *Session) onlySubmoduleReviews(comments []model.DraftCommentDTO, body, verdict string) bool {
	return len(comments) == 0 && strings.TrimSpace(body) == "" && verdict == "COMMENT" && len(s.subReviewURLs)+len(s.subCommentURLs) > 0
}

// resetDrafts drops the pending review state.
func (s *Session) resetDrafts() {
	s.pendingReviewID = 0
	s.synced = nil
	s.pendingComments = nil
	s.pendingHeadSHA = ""
	s.subReviewURLs, s.subCommentURLs, s.orphans = nil, nil, nil
	s.claimed, s.uncertain, s.parentAttempt = nil, nil, nil
}

// submitParentReview submits req with comments on the loaded PR.
func (s *Session) submitParentReview(req model.ReviewSubmitRequest, comments []model.DraftCommentDTO) (*github.PullRequestReview, error) {
	var lineComments []*github.DraftReviewComment
	var graphQLComments []model.DraftCommentDTO
	for _, c := range comments {
		if c.Line == 0 || c.ThreadID != "" {
			graphQLComments = append(graphQLComments, c)
		} else {
			lineComments = append(lineComments, draftCommentToGitHub(c))
		}
	}

	if s.synced != nil {
		return s.submitSynced(req, comments)
	}
	commitSHA := s.reviewCommitSHA()
	request := &github.PullRequestReviewRequest{
		CommitID: &commitSHA,
		Body:     &req.Body,
		Event:    &req.Verdict,
		Comments: lineComments,
	}
	if len(graphQLComments) > 0 {
		return s.submitReviewOverGraphQL(request, graphQLComments)
	}
	return s.createReview(s.prOwner, s.prRepo, s.prNumber, request)
}

type draftGroup struct {
	sub    *prSubmodule
	drafts []model.DraftCommentDTO
}

// postSubmoduleReviews posts the drafts that can go to submodule PRs as one review per PR, as
// choices say, and drops each review's drafts once it is posted. Folded groups keep their drafts.
func (s *Session) postSubmoduleReviews(choices []model.SubmoduleReviewChoice) error {
	for _, g := range s.submoduleDraftGroups() {
		c := choiceFor(choices, g.sub.path)
		switch c.Mode {
		case "fold":
			continue
		case "comments":
			if err := s.postSubmoduleComments(g); err != nil {
				return err
			}
			continue
		}
		url, err := s.postSubmoduleReview(g.sub, g.drafts, c)
		s.settle(g.drafts, err, model.InFlightReviewDTO{Verdict: c.Verdict, Body: c.Body}, g.sub)
		if err != nil {
			return submoduleError(g.sub, "submit review", err)
		}
		s.subReviewURLs = append(s.subReviewURLs, url)
		s.pendingComments = slices.DeleteFunc(s.pendingComments, func(d model.DraftCommentDTO) bool {
			return d.Submodule == g.sub.path && s.canGoToSubmodulePR(d)
		})
	}
	return nil
}

// postSubmoduleComments posts g's drafts one at a time as single comments on its submodule's PR,
// each leaving the pending drafts as soon as it is posted.
func (s *Session) postSubmoduleComments(g draftGroup) error {
	sub := g.sub
	for _, d := range g.drafts {
		rel := d
		rel.Path = sub.rel(d.Path)
		created, err := s.postReviewComment(sub.Owner, sub.Repo, sub.pr.GetNumber(), sub.pr.GetHead().GetSHA(), rel, sendUnlessPosted)
		s.settle([]model.DraftCommentDTO{d}, err, model.InFlightReviewDTO{}, sub)
		if err != nil {
			return submoduleError(sub, "comment", err)
		}
		s.subCommentURLs = append(s.subCommentURLs, created.GetHTMLURL())
		if i := slices.Index(s.pendingComments, d); i >= 0 {
			s.pendingComments = slices.Delete(s.pendingComments, i, i+1)
		}
	}
	return nil
}

// submoduleDraftGroups groups the pending drafts that can go to a submodule PR by submodule.
func (s *Session) submoduleDraftGroups() []draftGroup {
	var groups []draftGroup
	for _, d := range s.pendingComments {
		if !s.canGoToSubmodulePR(d) {
			continue
		}
		sub := s.prSubmodules[d.Submodule]
		i := slices.IndexFunc(groups, func(g draftGroup) bool { return g.sub == sub })
		if i < 0 {
			groups, i = append(groups, draftGroup{sub: sub}), len(groups)
		}
		groups[i].drafts = append(groups[i].drafts, d)
	}
	return groups
}

// postSubmoduleReview posts drafts as a review on sub's PR with c's verdict and text, and returns its URL.
func (s *Session) postSubmoduleReview(sub *prSubmodule, drafts []model.DraftCommentDTO, c model.SubmoduleReviewChoice) (string, error) {
	var lineComments []*github.DraftReviewComment
	var fileComments []model.DraftCommentDTO
	for _, d := range drafts {
		d.Path = sub.rel(d.Path)
		if d.Line == 0 {
			fileComments = append(fileComments, d)
		} else {
			lineComments = append(lineComments, draftCommentToGitHub(d))
		}
	}
	req := &github.PullRequestReviewRequest{CommitID: new(sub.pr.GetHead().GetSHA()), Comments: lineComments}
	if len(fileComments) == 0 {
		req.Body, req.Event = &c.Body, &c.Verdict
		return s.createSubmoduleReview(sub, req)
	}
	return s.postSubmoduleFileReview(sub, req, fileComments, c.Body, c.Verdict)
}

// postSubmoduleFileReview posts req plus file-level comments as a review on sub's PR: file-level comments can only
// join a pending review, over GraphQL.
func (s *Session) postSubmoduleFileReview(sub *prSubmodule, req *github.PullRequestReviewRequest, fileComments []model.DraftCommentDTO, body, verdict string) (string, error) {
	owner, repo, number := sub.Owner, sub.Repo, sub.pr.GetNumber()
	pending, err := s.createReview(owner, repo, number, req)
	if err != nil {
		return "", err
	}
	review, err := s.finishSubmoduleReview(sub, pending, fileComments, body, verdict)
	var u *uncertainError
	if errors.As(err, &u) {
		return "", err
	}
	if err != nil {
		// Left behind, it would block the retry: GitHub allows one pending review per user.
		if derr := s.deletePendingReview(owner, repo, number, pending.GetID()); derr != nil {
			logger.L.Warn("could not delete half-built submodule review", "pr", sub.prName(), "err", derr)
			s.orphans = append(s.orphans, orphanReview{owner, repo, number, pending.GetID()})
		}
		return "", err
	}
	return review.GetHTMLURL(), nil
}

func (s *Session) finishSubmoduleReview(sub *prSubmodule, pending *github.PullRequestReview, files []model.DraftCommentDTO, body, verdict string) (*github.PullRequestReview, error) {
	httpClient := s.gitHubHTTP()
	for _, c := range files {
		if err := ghapi.AddFileReviewThread(s.ctx, httpClient, pending.GetNodeID(), c.Path, c.Body); err != nil {
			return nil, err
		}
	}
	return s.submitPending(orphanReview{sub.Owner, sub.Repo, sub.pr.GetNumber(), pending.GetID()}, github.PullRequestSubmitReviewRequest{Body: &body, Event: verdict})
}

// createSubmoduleReview posts req, a review with only line comments, on sub's PR and returns its URL.
func (s *Session) createSubmoduleReview(sub *prSubmodule, req *github.PullRequestReviewRequest) (string, error) {
	review, err := s.createReview(sub.Owner, sub.Repo, sub.pr.GetNumber(), req)
	return review.GetHTMLURL(), err
}

// submoduleError is err, from sending drafts to s's PR to what, as SubmitReview reports it.
func submoduleError(s *prSubmodule, what string, err error) error {
	if hasPendingReview(err) {
		return pendingReviewError(s)
	}
	return fmt.Errorf("github: %s on %s: %w", what, s.prName(), err)
}

func pendingReviewError(s *prSubmodule) error {
	return fmt.Errorf("github: you already have a pending review on %s; submit or discard it on GitHub", s.prName())
}

// hasPendingReview reports whether err is GitHub refusing a new review because the user already has a pending one on that PR.
func hasPendingReview(err error) bool {
	var e *github.ErrorResponse
	return errors.As(err, &e) && e.Response != nil && e.Response.StatusCode == http.StatusUnprocessableEntity &&
		strings.Contains(e.Error(), "pending review")
}

// orphanReview is a pending review a failed submit left on owner/repo#number.
type orphanReview struct {
	owner, repo string
	number      int
	id          int64
}

// dropPendingReview deletes the pending review on the loaded PR and those failed submits left, if any.
func (s *Session) dropPendingReview() error {
	if s.pendingReviewID != 0 && s.synced == nil {
		if err := s.deletePendingReview(s.prOwner, s.prRepo, s.prNumber, s.pendingReviewID); err != nil {
			return err
		}
		s.pendingReviewID = 0
	}
	for len(s.orphans) > 0 {
		o := s.orphans[0]
		if err := s.deletePendingReview(o.owner, o.repo, o.number, o.id); err != nil {
			return err
		}
		s.orphans = s.orphans[1:]
	}
	return nil
}

// deletePendingReview deletes review id on owner/repo#number; one already gone counts as deleted.
func (s *Session) deletePendingReview(owner, repo string, number int, id int64) error {
	_, resp, err := s.api().PullRequests.DeletePendingReview(s.ctx, owner, repo, number, id)
	if err != nil && (resp == nil || resp.StatusCode != http.StatusNotFound) {
		return fmt.Errorf("github: delete pending review: %w", err)
	}
	return nil
}

// submitReviewOverGraphQL submits req plus file-level comments and replies, which the REST review
// endpoint cannot take: they join the review over GraphQL while it is still pending.
func (s *Session) submitReviewOverGraphQL(req *github.PullRequestReviewRequest, comments []model.DraftCommentDTO) (*github.PullRequestReview, error) {
	event, body := *req.Event, req.Body
	req.Event, req.Body = nil, nil
	pending, err := s.createReview(s.prOwner, s.prRepo, s.prNumber, req)
	if err != nil {
		return nil, err
	}
	// Should a step below fail, a retry deletes this half-built review before starting over.
	s.pendingReviewID = pending.GetID()

	httpClient := s.gitHubHTTP()
	for _, c := range comments {
		var err error
		if c.ThreadID != "" {
			_, err = ghapi.AddReviewThreadReply(s.ctx, httpClient, pending.GetNodeID(), c.ThreadID, c.Body)
		} else {
			err = ghapi.AddFileReviewThread(s.ctx, httpClient, pending.GetNodeID(), c.Path, c.Body)
		}
		if err != nil {
			return nil, err
		}
	}
	review, err := s.submitPending(orphanReview{s.prOwner, s.prRepo, s.prNumber, pending.GetID()}, github.PullRequestSubmitReviewRequest{Body: body, Event: event})
	var u *uncertainError
	if err == nil || errors.As(err, &u) {
		// An uncertain review is the next submit's to look up, not to delete.
		s.pendingReviewID = 0
	}
	return review, err
}

// pendingBefore returns the ID of the viewer's pending review on owner/repo#number, 0 when there is none.
func (s *Session) pendingBefore(owner, repo string, number int) (int64, error) {
	r, err := s.findPendingReview(owner, repo, number)
	if err != nil {
		return 0, fmt.Errorf("github: list reviews: %w", err)
	}
	return r.GetID(), nil
}

// findPendingReview returns the authenticated user's PENDING review on owner/repo#number, or nil.
// GitHub shows PENDING reviews only to their author, so any one found is ours.
func (s *Session) findPendingReview(owner, repo string, number int) (*github.PullRequestReview, error) {
	return s.findReview(s.ctx, owner, repo, number, func(r *github.PullRequestReview) bool { return r.GetState() == "PENDING" })
}

// findReview returns the first review on owner/repo#number that match accepts, or nil.
func (s *Session) findReview(ctx context.Context, owner, repo string, number int, match func(*github.PullRequestReview) bool) (*github.PullRequestReview, error) {
	for r, err := range s.api().PullRequests.ListReviewsIter(ctx, owner, repo, number, &github.ListOptions{PerPage: 100}) {
		if err != nil {
			return nil, err
		}
		if match(r) {
			return r, nil
		}
	}
	return nil, nil
}

// reviewCommitSHA is the commit a review is submitted against: the one pending drafts on the PR's own files were
// written on, else the PR head.
func (s *Session) reviewCommitSHA() string {
	return cmp.Or(s.parentHeadSHA(), s.prCache.HeadSHA)
}

// draftCommentToGitHub converts a DraftCommentDTO to a go-github DraftReviewComment.
func draftCommentToGitHub(c model.DraftCommentDTO) *github.DraftReviewComment {
	dc := &github.DraftReviewComment{
		Path: &c.Path,
		Body: &c.Body,
		Line: &c.Line,
		Side: &c.Side,
	}
	if c.StartLine > 0 {
		dc.StartLine = &c.StartLine
		dc.StartSide = &c.StartSide
	}
	return dc
}
