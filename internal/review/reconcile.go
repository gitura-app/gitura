package review

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// clockSkew is how much earlier than the failed attempt, by our clock, GitHub may date what it created.
const clockSkew = time.Minute

// ambiguous reports whether a failed write may still have gone through: GitHub answered 5xx, nothing, or 2xx
// with a body that could not be read or decoded.
func ambiguous(resp *github.Response) bool {
	return resp == nil || resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode/100 == 2
}

// errNoReview is a 2xx answer to a review write that did not identify the review: go-github decodes an empty,
// null or {} body without error.
var errNoReview = errors.New("GitHub's answer did not identify the review")

// reviewStates maps a review event sent to GitHub to the state of the review it creates.
var reviewStates = map[string]string{"APPROVE": "APPROVED", "REQUEST_CHANGES": "CHANGES_REQUESTED", "COMMENT": "COMMENTED"}

// claim is a comment, or a review when review is set, that a submit counts as posted.
type claim struct {
	review bool
	id     int64
}

func (s *Session) markClaimed(review bool, id int64) {
	if s.claimed == nil {
		s.claimed = map[claim]bool{}
	}
	s.claimed[claim{review, id}] = true
}

// finder reports whether a send started at the time given went through, and the URL of what it posted.
type finder func(start time.Time) (url string, found bool, err error)

// uncertainError is a send that may have gone through: GitHub's answer and the lookup after it both failed.
// find looks again for what that send, to its destination with its payload, would have posted.
type uncertainError struct {
	start time.Time
	err   error
	find  finder
	// review is set for a review, else the send was a single comment; where names its pull request, and
	// parent is set when that is the loaded PR, else path is the submodule's.
	review, parent bool
	where, path    string
	// sent is the review's verdict and text.
	sent model.InFlightReviewDTO
	// pending is the review a submit of a pending review left, nil for other sends.
	pending *orphanReview
	// unknownPending is set for a create of a pending review: one it left, of unknown ID, blocks the next.
	unknownPending bool
	// folded counts the submodule drafts the loaded PR's review quoted in its text.
	folded int
}

func (e *uncertainError) Error() string { return e.err.Error() }

func (e *uncertainError) Unwrap() error { return e.err }

// errFrozen refuses a change to a draft, or to its submodule's choice, while a send of it has an unknown outcome.
var errFrozen = errors.New("conflict: this comment's earlier submit may have reached GitHub; submit again to settle it first")

// mode is the submodule choice u sent its drafts with.
func (u *uncertainError) mode() string {
	if u.review {
		return "review"
	}
	return "comments"
}

// inFlight is the review u sent, nil when u is nil or sent single comments.
func (u *uncertainError) inFlight() *model.InFlightReviewDTO {
	if u == nil || !u.review {
		return nil
	}
	sent := u.sent
	return &sent
}

// frozenModes maps each submodule with a send of unknown outcome to that send while its PR, still the one sent
// to, takes one of the drafts sent: the submodule's choice is held to its mode, verdict and text until a submit
// settles the send. Drafts that can no longer go there fold, and the submit settles the send before writing anything.
func (s *Session) frozenModes() map[string]*uncertainError {
	sends := map[string]*uncertainError{}
	for _, d := range s.pendingComments {
		u := s.uncertain[d.ID]
		if u != nil && !u.parent && s.prSubmodules[u.path].prName() == u.where && s.canGoToSubmodulePR(d) {
			sends[u.path] = u
		}
	}
	return sends
}

// checkFrozen rejects a request that changes what a send of unknown outcome sent: a submodule's mode, or the
// verdict or text of a review, the loaded PR's included.
func (s *Session) checkFrozen(req model.ReviewSubmitRequest) error {
	for path, u := range s.frozenModes() {
		c := choiceFor(req.Submodules, path)
		if c.Mode != u.mode() || (u.review && u.sent != model.InFlightReviewDTO{Verdict: c.Verdict, Body: c.Body}) {
			return errFrozen
		}
	}
	if p := s.parentAttempt; p != nil && p.sent != (model.InFlightReviewDTO{Verdict: req.Verdict, Body: req.Body}) {
		return errFrozen
	}
	return nil
}

// sendUnlessPosted runs send, which reports GitHub's answer; after a send that fails ambiguously, find looks
// for what it posted. A failed find leaves the outcome unknown: the error is then an *uncertainError.
func sendUnlessPosted(find finder, send func() (*github.Response, error)) error {
	start := time.Now()
	resp, err := send()
	if err == nil || !ambiguous(resp) {
		return err
	}
	_, found, ferr := find(start)
	switch {
	case ferr != nil:
		logger.L.Warn("could not check whether a failed request went through", "err", ferr)
		return &uncertainError{start: start, err: err, find: find}
	case found:
		return nil
	}
	return err
}

// sender sends with send, and after a send that fails ambiguously looks with find for what it posted.
type sender func(find finder, send func() (*github.Response, error)) error

// immediateKey is a single comment PostImmediateComment sends to where's pull request: a line comment at commit,
// or a conversation comment when commit is "".
type immediateKey struct {
	where, commit string
	comment       commentKey
}

// errPostedEarlier is a retried comment found already posted by a send to an earlier commit of the pull request.
var errPostedEarlier = errors.New("conflict: this comment was already posted on an earlier commit; reload to see it")

// sendOnce is sendUnlessPosted for the single comment key, which a retry sends again: an earlier send of it of
// unknown outcome is looked for first, and when found nothing is sent.
func (s *Session) sendOnce(key immediateKey) sender {
	return func(find finder, send func() (*github.Response, error)) error {
		if err := s.settleMoved(key); err != nil {
			return err
		}
		if u := s.immediate[key]; u != nil {
			_, found, err := find(u.start)
			if err != nil {
				return uncheckedError(u, err)
			}
			delete(s.immediate, key)
			if found {
				return nil
			}
		}
		err := sendUnlessPosted(find, send)
		var u *uncertainError
		if errors.As(err, &u) {
			u.where = key.where
			if s.immediate == nil {
				s.immediate = map[immediateKey]*uncertainError{}
			}
			s.immediate[key] = u
		}
		return err
	}
}

// settleMoved looks, before key is sent, for an earlier send of the same comment of unknown outcome to another
// commit, which only that send's own finder can match; found, the comment is not sent again.
func (s *Session) settleMoved(key immediateKey) error {
	for k, u := range s.immediate {
		if k.where != key.where || k.comment != key.comment || k.commit == key.commit {
			continue
		}
		_, found, err := u.find(u.start)
		if err != nil {
			return uncheckedError(u, err)
		}
		delete(s.immediate, k)
		if found {
			return errPostedEarlier
		}
	}
	return nil
}

// settle records, for drafts just sent as review sent (or single comments, when sent has no verdict) to sub's PR,
// or the loaded PR's when sub is nil, whether err leaves it unknown if they went through.
func (s *Session) settle(drafts []model.DraftCommentDTO, err error, sent model.InFlightReviewDTO, sub *prSubmodule) {
	var u *uncertainError
	unknown := errors.As(err, &u)
	if unknown {
		u.review, u.sent, u.parent = sent.Verdict != "", sent, sub == nil
		u.where = fmt.Sprintf("%s/%s#%d", s.prOwner, s.prRepo, s.prNumber)
		if sub != nil {
			u.where, u.path = sub.prName(), sub.path
		}
		if s.uncertain == nil {
			s.uncertain = map[int64]*uncertainError{}
		}
	}
	if sub == nil {
		s.parentAttempt = nil
		if unknown {
			s.parentAttempt = u
		}
	}
	for _, d := range drafts {
		if unknown {
			s.uncertain[d.ID] = u
		} else {
			delete(s.uncertain, d.ID)
		}
	}
}

// reconcileUncertain looks, for each pending draft whose last send may have gone through, and for the loaded
// PR's review, for what that send posted, reading only. Drafts found posted leave the pending ones; the others
// are free to go again. A lookup that fails again returns an error before anything is sent. parentURL is the
// loaded PR's review, when found, and folded the submodule drafts its text quoted.
func (s *Session) reconcileUncertain() (parentURL string, folded int, err error) {
	for u := s.nextUncertain(); u != nil; u = s.nextUncertain() {
		url, found, err := u.find(u.start)
		if err != nil {
			return "", 0, uncheckedError(u, err)
		}
		sent := s.forget(u)
		if !found {
			continue
		}
		s.pendingComments = slices.DeleteFunc(s.pendingComments, func(p model.DraftCommentDTO) bool { return sent[p.ID] })
		switch {
		case u.parent:
			parentURL, folded = url, u.folded
		case u.review:
			s.subReviewURLs = append(s.subReviewURLs, url)
		default:
			s.subCommentURLs = append(s.subCommentURLs, url)
		}
	}
	return parentURL, folded, nil
}

// nextUncertain is a send of unknown outcome still to look up: one a pending draft went with, else the loaded
// PR's review; nil when there is none.
func (s *Session) nextUncertain() *uncertainError {
	if i := slices.IndexFunc(s.pendingComments, func(d model.DraftCommentDTO) bool { return s.uncertain[d.ID] != nil }); i >= 0 {
		return s.uncertain[s.pendingComments[i].ID]
	}
	return s.parentAttempt
}

func uncheckedError(u *uncertainError, err error) error {
	return fmt.Errorf("github: could not check whether an earlier attempt on %s went through, so nothing was sent: %w", u.where, err)
}

// forget drops send u from the uncertain ones and returns the IDs of the drafts it carried.
func (s *Session) forget(u *uncertainError) map[int64]bool {
	if s.parentAttempt == u {
		s.parentAttempt = nil
	}
	sent := map[int64]bool{}
	for id, v := range s.uncertain {
		if v == u {
			sent[id] = true
			delete(s.uncertain, id)
		}
	}
	return sent
}

// postedReviewComment returns, and claims, the viewer's unclaimed single comment on owner/repo#number matching
// sent and created since start, nil when there is none.
func (s *Session) postedReviewComment(owner, repo string, number int, sent github.CreatePullRequestCommentRequest, start time.Time) (*github.PullRequestComment, error) {
	login, err := s.viewerLogin()
	if err != nil {
		return nil, err
	}
	earliest := start.Add(-clockSkew)
	opts := &github.PullRequestListCommentsOptions{Since: earliest, ListOptions: github.ListOptions{PerPage: 100}}
	for c, err := range s.ghClient().PullRequests.ListCommentsIter(s.ctx, owner, repo, number, opts) {
		if err != nil {
			return nil, err
		}
		if c.GetUser().GetLogin() == login && !s.claimed[claim{false, c.GetID()}] && sameReviewComment(c, sent, earliest) {
			logger.L.Info("adopted a comment a failed request posted", "pr", fmt.Sprintf("%s/%s#%d", owner, repo, number), "id", c.GetID())
			s.markClaimed(false, c.GetID())
			return c, nil
		}
	}
	return nil, nil
}

func sameReviewComment(c *github.PullRequestComment, sent github.CreatePullRequestCommentRequest, earliest time.Time) bool {
	if c.GetCreatedAt().Before(earliest) || c.GetPath() != sent.Path || c.GetBody() != sent.Body || c.GetCommitID() != sent.CommitID {
		return false
	}
	if sent.Line == nil {
		return c.GetSubjectType() == "file"
	}
	return c.GetLine() == *sent.Line && c.GetSide() == *sent.Side && c.GetStartLine() == sent.GetStartLine() &&
		c.GetStartSide() == sent.GetStartSide()
}

// postedIssueComment returns the viewer's conversation comment on owner/repo#number reading body and
// created since start, nil when there is none.
func (s *Session) postedIssueComment(owner, repo string, number int, body string, start time.Time) (*github.IssueComment, error) {
	login, err := s.viewerLogin()
	if err != nil {
		return nil, err
	}
	since := start.Add(-clockSkew)
	opts := &github.IssueListCommentsOptions{Since: &since, ListOptions: github.ListOptions{PerPage: 100}}
	for c, err := range s.ghClient().Issues.ListCommentsIter(s.ctx, owner, repo, number, opts) {
		if err != nil {
			return nil, err
		}
		if c.GetUser().GetLogin() == login && c.GetBody() == body && !c.GetCreatedAt().Before(since) {
			logger.L.Info("adopted a comment a failed request posted", "pr", fmt.Sprintf("%s/%s#%d", owner, repo, number), "id", c.GetID())
			return c, nil
		}
	}
	return nil, nil
}

// postedReview returns, and claims, the unclaimed review on owner/repo#number the viewer submitted since start
// like sent, with its verdict, commit, body and line comments, nil when there is none.
func (s *Session) postedReview(ctx context.Context, owner, repo string, number int, sent *github.PullRequestReviewRequest, start time.Time) (*github.PullRequestReview, error) {
	login, err := s.viewerLogin()
	if err != nil {
		return nil, err
	}
	earliest := start.Add(-clockSkew)
	var commentsErr error
	r, err := s.findReview(ctx, owner, repo, number, func(r *github.PullRequestReview) bool {
		if !reviewLike(r, sent, login, earliest) || s.claimed[claim{true, r.GetID()}] {
			return false
		}
		same, err := s.sameReviewComments(ctx, owner, repo, number, r, sent)
		commentsErr = cmp.Or(commentsErr, err)
		return same
	})
	if r == nil {
		return nil, cmp.Or(err, commentsErr)
	}
	if err != nil {
		return nil, err
	}
	logger.L.Info("adopted a review a failed request posted", "pr", fmt.Sprintf("%s/%s#%d", owner, repo, number), "review_id", r.GetID())
	s.markClaimed(true, r.GetID())
	return r, nil
}

// reviewLike reports whether login submitted r like sent, at earliest or after, its line comments aside.
func reviewLike(r *github.PullRequestReview, sent *github.PullRequestReviewRequest, login string, earliest time.Time) bool {
	return r.GetState() == reviewStates[sent.GetEvent()] && r.GetUser().GetLogin() == login && r.GetCommitID() == sent.GetCommitID() &&
		r.GetBody() == sent.GetBody() && !r.GetSubmittedAt().Before(earliest)
}

// createReview creates req on owner/repo#number, as a pending review when req has no event. After a create that
// fails ambiguously, createdReview looks for what it did; when that lookup fails too the error is an
// *uncertainError.
func (s *Session) createReview(owner, repo string, number int, req *github.PullRequestReviewRequest) (*github.PullRequestReview, error) {
	return s.createReviewIn(s.ctx, owner, repo, number, req)
}

// createReviewIn is createReview with the create request bound to ctx; lookups after it use the session's.
func (s *Session) createReviewIn(ctx context.Context, owner, repo string, number int, req *github.PullRequestReviewRequest) (*github.PullRequestReview, error) {
	at := orphanReview{owner, repo, number, 0}
	if req.Event == nil {
		before, err := s.pendingBefore(owner, repo, number)
		if err != nil {
			return nil, err
		}
		at.id = before
	}
	var review *github.PullRequestReview
	err := sendUnlessPosted(func(start time.Time) (string, bool, error) {
		r, err := s.createdReview(at, req, start)
		review = r
		return r.GetHTMLURL(), r != nil, err
	}, func() (*github.Response, error) {
		r, resp, err := s.ghClient().PullRequests.CreateReview(ctx, owner, repo, number, req)
		if err == nil && r.GetID() == 0 {
			err = errNoReview
		}
		if err == nil {
			review = r
			s.markClaimed(true, r.GetID())
		}
		return resp, err
	})
	var u *uncertainError
	if errors.As(err, &u) {
		u.unknownPending = req.Event == nil
	}
	return review, err
}

// createdReview finds what a create of sent on at's PR that failed ambiguously did: the review it submitted, when
// sent has an event. A pending review it left joins the orphans, for the next submit or discard to delete; at.id
// is the one there before.
func (s *Session) createdReview(at orphanReview, sent *github.PullRequestReviewRequest, start time.Time) (*github.PullRequestReview, error) {
	if sent.Event != nil {
		return s.postedReview(s.ctx, at.owner, at.repo, at.number, sent, start)
	}
	id, err := s.leftPending(at, sent)
	if o := (orphanReview{at.owner, at.repo, at.number, id}); id != 0 && !slices.Contains(s.orphans, o) {
		s.orphans = append(s.orphans, o)
	}
	return nil, err
}

// leftPending returns the ID of the viewer's pending review on at's PR like sent, else 0. It matches only one
// other than at's, the pending review there before the create: one started on github.com would lose its drafts.
func (s *Session) leftPending(at orphanReview, sent *github.PullRequestReviewRequest) (int64, error) {
	r, err := s.findPendingReview(at.owner, at.repo, at.number)
	if err != nil || r == nil || r.GetID() == at.id || r.GetCommitID() != sent.GetCommitID() {
		return 0, err
	}
	// GitHub's REST API omits line and side on pending comments; its review threads carry them.
	drafts, err := ghapi.FetchPendingReviewDrafts(s.ctx, s.gitHubHTTP(), at.owner, at.repo, at.number, r.GetID())
	if errors.Is(err, ghapi.ErrUnheldComments) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read the comments of pending review %d: %w", r.GetID(), err)
	}
	got := make([]commentKey, len(drafts))
	for i, d := range drafts {
		got[i] = draftKey(d)
	}
	if !sameComments(got, sent) {
		logger.L.Warn("SubmitReview: pending review left unclaimed", "review_id", r.GetID())
		return 0, nil
	}
	logger.L.Info("SubmitReview: adopted pending review created by a failed request", "pr", fmt.Sprintf("%s/%s#%d", at.owner, at.repo, at.number), "review_id", r.GetID())
	return r.GetID(), nil
}

// findUnknownPending looks up the pending reviews creates of unknown outcome may have left, adding them to the
// orphans, so a discard deletes them too.
func (s *Session) findUnknownPending() error {
	for _, u := range s.attempts() {
		if !u.unknownPending {
			continue
		}
		if s.ghClient() == nil {
			return fmt.Errorf("auth: not authenticated")
		}
		if _, _, err := u.find(u.start); err != nil {
			return fmt.Errorf("github: could not check for a pending review an earlier attempt may have left on %s, so nothing was discarded: %w", u.where, err)
		}
		s.forget(u)
	}
	return nil
}

// attempts lists each send of unknown outcome once, the loaded PR's review included.
func (s *Session) attempts() []*uncertainError {
	var all []*uncertainError
	for _, u := range s.uncertain {
		if !slices.Contains(all, u) {
			all = append(all, u)
		}
	}
	if s.parentAttempt != nil && !slices.Contains(all, s.parentAttempt) {
		all = append(all, s.parentAttempt)
	}
	return all
}

// submitPending submits pending review p with req. When GitHub's answer and the review's state after it both
// fail, the error is an *uncertainError.
func (s *Session) submitPending(p orphanReview, req github.PullRequestSubmitReviewRequest) (*github.PullRequestReview, error) {
	start := time.Now()
	review, resp, err := s.ghClient().PullRequests.SubmitReview(s.ctx, p.owner, p.repo, p.number, p.id, req)
	if err == nil && review.GetID() == 0 {
		err = errNoReview
	}
	if err == nil || !ambiguous(resp) {
		return review, err
	}
	return s.readBackSubmit(p, req, start, err)
}

// readBackSubmit reads pending review p back after its submit req, started at start, failed with err without
// telling whether GitHub applied it.
func (s *Session) readBackSubmit(p orphanReview, req github.PullRequestSubmitReviewRequest, start time.Time, err error) (*github.PullRequestReview, error) {
	r, _, gerr := s.ghClient().PullRequests.GetReview(s.ctx, p.owner, p.repo, p.number, p.id)
	switch {
	case gerr == nil && r.GetID() == p.id && r.GetState() == "PENDING":
		return nil, err
	case gerr == nil && submitted(r, p.id) && s.submittedAs(r, p, req):
		s.markClaimed(true, p.id)
		return r, nil
	case gerr == nil && submitted(r, p.id):
		return nil, err
	}
	logger.L.Warn("could not check whether a failed review was submitted", "err", gerr, "state", r.GetState())
	return nil, &uncertainError{start: start, err: err, find: s.pendingOutcome(p, req), pending: &p}
}

// submitted reports whether r is review id, read back submitted.
func submitted(r *github.PullRequestReview, id int64) bool {
	return r.GetID() == id && slices.Contains([]string{"APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED"}, r.GetState())
}

// submittedAs reports whether r, review p read back submitted, is req's submit. Only the synced review can be
// another client's submit: gitura loaded it from GitHub, so the user can submit it there too.
func (s *Session) submittedAs(r *github.PullRequestReview, p orphanReview, req github.PullRequestSubmitReviewRequest) bool {
	if !s.isSynced(p) {
		return true
	}
	state := map[string]string{"APPROVE": "APPROVED", "REQUEST_CHANGES": "CHANGES_REQUESTED", "COMMENT": "COMMENTED"}[req.GetEvent()]
	// An approval or change request can be dismissed by the time it is read back.
	stateOK := r.GetState() == state || r.GetState() == "DISMISSED" && state != "COMMENTED"
	normalize := func(b string) string { return strings.TrimSpace(strings.ReplaceAll(b, "\r\n", "\n")) }
	return stateOK && normalize(r.GetBody()) == normalize(req.GetBody())
}

// isSynced reports whether p is the synced review.
func (s *Session) isSynced(p orphanReview) bool {
	return s.synced != nil && p == orphanReview{s.prOwner, s.prRepo, s.prNumber, s.synced.id}
}

// pendingOutcome finds what an uncertain submit req of pending review p published: the review once submitted,
// nothing once it is gone or still pending. One still pending joins the orphans, so the submit deletes it and
// sends its drafts again with what it now chooses, unless it is the synced review, which the submit edits again.
// The synced review submitted otherwise than req was submitted on GitHub; the next submit's read finds that.
func (s *Session) pendingOutcome(p orphanReview, req github.PullRequestSubmitReviewRequest) finder {
	return func(time.Time) (string, bool, error) {
		r, gone, err := s.readReview(p)
		switch {
		case gone:
			return "", false, nil
		case err != nil:
			return "", false, err
		case r.GetID() == p.id && r.GetState() == "PENDING":
			if !s.isSynced(p) {
				s.orphans = append(s.orphans, p)
			}
			return "", false, nil
		case !submitted(r, p.id):
			return "", false, fmt.Errorf("GitHub read review %d back as neither that review pending nor submitted", p.id)
		case !s.submittedAs(r, p, req):
			return "", false, nil
		}
		s.markClaimed(true, p.id)
		return r.GetHTMLURL(), true, nil
	}
}

// readReview reads review p; gone is set when GitHub no longer has it.
func (s *Session) readReview(p orphanReview) (r *github.PullRequestReview, gone bool, err error) {
	r, resp, err := s.ghClient().PullRequests.GetReview(s.ctx, p.owner, p.repo, p.number, p.id)
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return nil, true, nil
	}
	return r, false, err
}

// commentKey is what a line comment is matched on.
type commentKey struct {
	path      string
	line      int
	side      string
	startLine int
	startSide string
	body      string
}

func draftKey(d model.DraftCommentDTO) commentKey {
	return commentKey{d.Path, d.Line, d.Side, d.StartLine, d.StartSide, d.Body}
}

// sameReviewComments reports whether submitted review r holds exactly sent's line comments.
func (s *Session) sameReviewComments(ctx context.Context, owner, repo string, number int, r *github.PullRequestReview, sent *github.PullRequestReviewRequest) (bool, error) {
	var got []commentKey
	for c, err := range s.ghClient().PullRequests.ListReviewCommentsIter(ctx, owner, repo, number, r.GetID(), &github.ListOptions{PerPage: 100}) {
		if err != nil {
			return false, fmt.Errorf("read the comments of review %d: %w", r.GetID(), err)
		}
		got = append(got, commentKey{c.GetPath(), c.GetLine(), c.GetSide(), c.GetStartLine(), c.GetStartSide(), c.GetBody()})
	}
	return sameComments(got, sent), nil
}

// sameComments reports whether got are exactly sent's line comments.
func sameComments(got []commentKey, sent *github.PullRequestReviewRequest) bool {
	count := map[commentKey]int{}
	for _, k := range got {
		count[k]++
	}
	for _, c := range sent.Comments {
		count[commentKey{c.GetPath(), c.GetLine(), c.GetSide(), c.GetStartLine(), c.GetStartSide(), c.GetBody()}]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return true
}
