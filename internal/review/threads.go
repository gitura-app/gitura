package review

import (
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

// GetCommentThreads returns the pull request's review threads.
// When includeResolved is false, resolved threads are excluded.
// Error prefixes: as LoadPR's, which it calls first when needed.
func (s *Session) GetCommentThreads(includeResolved bool) ([]model.CommentThreadDTO, error) {
	l, err := s.Ensure()
	if err != nil {
		return nil, err
	}
	if includeResolved {
		return l.Threads, nil
	}
	return slices.DeleteFunc(l.Threads, func(t model.CommentThreadDTO) bool { return t.Resolved }), nil
}

// ReloadReviewActivity re-fetches the pull request's review threads, general comments and submitted reviews, so
// new ones appear. Returns all threads, resolved included.
// Error prefixes: "auth:" — no client; "notfound:" — PR absent; "github:" — API error.
func (s *Session) ReloadReviewActivity() ([]model.CommentThreadDTO, error) {
	if s.ghClient() == nil {
		return nil, fmt.Errorf("auth: not authenticated")
	}
	if s.summary() == nil {
		return s.GetCommentThreads(true)
	}
	_, err := s.reloadActivity()
	return s.Loaded().Threads, err
}

// reloadActivity is ReloadReviewActivity for a loaded pull request; kept is false when a change made here meanwhile
// overtook it, so it stored nothing.
func (s *Session) reloadActivity() (kept bool, err error) {
	started := s.nextSeq()
	talk, err := s.fetchConversation(nil)
	if err != nil {
		return false, err
	}
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	return s.keepConversation(talk, started), nil
}

// ReplyToComment posts a reply to an existing review thread.
// threadRootID identifies the thread by its root comment's database ID.
// Returns the new ReviewCommentDTO on success and adds it to the thread.
// Error prefixes: "validation:" — empty body; "notfound:thread" — unknown thread; "github:" — API error. After one
// Uncertain accepts, the reply may have reached GitHub all the same.
func (s *Session) ReplyToComment(threadRootID int64, body string) (model.ReviewCommentDTO, error) {
	return s.Reply(s.ctx, threadRootID, body)
}

// Reply is ReplyToComment with its requests bound to ctx.
func (s *Session) Reply(ctx context.Context, threadRootID int64, body string) (model.ReviewCommentDTO, error) {
	if strings.TrimSpace(body) == "" {
		return model.ReviewCommentDTO{}, fmt.Errorf("validation:body required")
	}
	if err := s.HasThread(threadRootID); err != nil {
		return model.ReviewCommentDTO{}, err
	}

	var created *github.PullRequestComment
	var answer *github.Response
	err := sendUnlessPosted(func(start time.Time) (string, bool, error) {
		c, err := s.postedReply(ctx, threadRootID, body, start)
		created = c
		return c.GetHTMLURL(), c != nil, err
	}, func() (*github.Response, error) {
		c, resp, err := s.api().PullRequests.CreateCommentInReplyTo(ctx, s.prOwner, s.prRepo, s.prNumber, body, threadRootID)
		created, answer = c, resp
		return resp, err
	})
	if err != nil && !Uncertain(err) && ambiguous(answer) {
		// Not listed right after the send doesn't mean GitHub won't still create it.
		err = &uncertainError{err: err}
	}
	if err != nil {
		return model.ReviewCommentDTO{}, fmt.Errorf("github: create comment: %w", err)
	}

	dto := s.keepReply(threadRootID, created)
	logger.L.Info("ReplyToComment complete", "thread_root_id", threadRootID, "new_comment_id", dto.ID)
	s.changed()
	return dto, nil
}

// FindReply returns the viewer's reply reading body on thread threadRootID, posted since start, and adds it to the
// thread; ok is false when there is none.
// Error prefixes: "notfound:thread" — unknown thread; "github:" — API error.
func (s *Session) FindReply(ctx context.Context, threadRootID int64, body string, start time.Time) (reply model.ReviewCommentDTO, ok bool, err error) {
	if err := s.HasThread(threadRootID); err != nil {
		return model.ReviewCommentDTO{}, false, err
	}
	c, err := s.postedReply(ctx, threadRootID, body, start)
	if err != nil {
		return model.ReviewCommentDTO{}, false, fmt.Errorf("github: look for an earlier reply: %w", err)
	}
	if c == nil {
		return model.ReviewCommentDTO{}, false, nil
	}
	return s.keepReply(threadRootID, c), true, nil
}

// Uncertain reports whether err ended a send that may have reached GitHub all the same.
func Uncertain(err error) bool {
	var u *uncertainError
	return errors.As(err, &u) && !errors.Is(err, ErrSignedOut)
}

// HasThread checks that thread rootID is on the pull request and takes replies, reading its threads again when it
// isn't among those loaded: it may be newer than them. One the user's unsubmitted review starts doesn't count.
// Error prefixes: "notfound:thread" — unknown thread; else as LoadPR's.
func (s *Session) HasThread(rootID int64) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return err
	}
	for range reloadTries {
		if s.takesReplies(rootID) {
			return nil
		}
		kept, err := s.reloadActivity()
		if err != nil {
			return err
		}
		if kept {
			break
		}
	}
	if !s.takesReplies(rootID) {
		return fmt.Errorf("notfound:thread %d", rootID)
	}
	return nil
}

// reloadTries is how often HasThread reads the threads when changes made here keep overtaking it.
const reloadTries = 3

func (s *Session) takesReplies(rootID int64) bool {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	i := s.threadIndex(rootID)
	return i >= 0 && (len(s.threads[i].Comments) == 0 || !s.threads[i].Comments[0].Pending)
}

// keepReply adds c to thread rootID unless a reload already did, and returns it.
func (s *Session) keepReply(rootID int64, c *github.PullRequestComment) model.ReviewCommentDTO {
	dto := model.ReviewCommentDTO{
		ID:           c.GetID(),
		InReplyToID:  rootID,
		ReviewID:     c.GetPullRequestReviewID(),
		Body:         c.GetBody(),
		AuthorLogin:  c.GetUser().GetLogin(),
		AuthorAvatar: c.GetUser().GetAvatarURL(),
		CreatedAt:    c.GetCreatedAt().UTC().Format("2006-01-02T15:04:05Z"),
		IsSuggestion: strings.Contains(c.GetBody(), "```suggestion"),
		HTMLURL:      c.GetHTMLURL(),
	}
	s.editData(func() {
		i := s.threadIndex(rootID)
		if i < 0 || slices.ContainsFunc(s.threads[i].Comments, func(c model.ReviewCommentDTO) bool { return c.ID == dto.ID }) {
			return
		}
		s.threads[i].Comments = append(s.threads[i].Comments, dto)
	})
	return dto
}

// postedReply returns the viewer's reply on thread rootID reading body and created since start, nil when there is
// none.
func (s *Session) postedReply(ctx context.Context, rootID int64, body string, start time.Time) (*github.PullRequestComment, error) {
	login, err := s.viewerLogin()
	if err != nil {
		return nil, err
	}
	since := start.Add(-clockSkew)
	opts := &github.PullRequestListCommentsOptions{Since: since, ListOptions: github.ListOptions{PerPage: 100}}
	for c, err := range s.api().PullRequests.ListCommentsIter(ctx, s.prOwner, s.prRepo, s.prNumber, opts) {
		if err != nil {
			return nil, err
		}
		if c.GetInReplyTo() == rootID && c.GetUser().GetLogin() == login && SameText(c.GetBody(), body) && !c.GetCreatedAt().Before(since) {
			return c, nil
		}
	}
	return nil, nil
}

// SameText reports whether a and b are the same text but for what GitHub may change in a body it stores: line endings
// and surrounding space.
func SameText(a, b string) bool {
	normal := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	return normal(a) == normal(b)
}

// UpdateBodyIfUnchanged replaces the PR description or a comment body with next, but only
// while GitHub still holds expected, so a stale view can't overwrite someone else's edit.
// kind is "pr_body", "issue_comment", "review_comment" or "review"; id is ignored for "pr_body".
// Error prefixes: "conflict:" — the body changed on GitHub; "github:" — API error.
func (s *Session) UpdateBodyIfUnchanged(kind string, id int64, expected, next string) (string, error) {
	if s.ghClient() == nil {
		return "", fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return "", err
	}

	var err error
	switch kind {
	case "pr_body":
		err = s.updatePRBody(expected, next)
	case "issue_comment":
		err = s.updateIssueCommentBody(id, expected, next)
	case "review_comment":
		err = s.updateReviewCommentBody(s.ctx, id, expected, next)
	case "review":
		err = s.updateReviewBody(id, expected, next)
	default:
		return "", fmt.Errorf("validation:unknown kind %q", kind)
	}
	if err != nil {
		return "", err
	}

	logger.L.Info("UpdateBodyIfUnchanged complete", "kind", kind, "id", id)
	s.changed()
	return next, nil
}

// EditReply replaces the text of the user's reply id with next while GitHub still holds expected, its requests bound
// to ctx.
// Error prefixes: "conflict:" — the body changed on GitHub; "github:" — API error.
func (s *Session) EditReply(ctx context.Context, id int64, expected, next string) error {
	err := s.updateReviewCommentBody(ctx, id, expected, next)
	if err == nil {
		s.changed()
	}
	return err
}

func bodyConflict(current, expected string) error {
	if current != expected {
		return fmt.Errorf("conflict: this comment changed on GitHub; refresh to see the latest")
	}
	return nil
}

func (s *Session) updatePRBody(expected, next string) error {
	pr, _, err := s.api().PullRequests.Get(s.ctx, s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return fmt.Errorf("github: get pull request: %w", err)
	}
	if err := bodyConflict(pr.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.api().PullRequests.Edit(s.ctx, s.prOwner, s.prRepo, s.prNumber, &github.PullRequest{Body: &next}); err != nil {
		return fmt.Errorf("github: edit pull request: %w", err)
	}
	s.prMu.Lock()
	defer s.prMu.Unlock()
	s.editData(func() {
		pr := *s.prCache
		pr.Body = next
		s.prCache, s.bodyAt = &pr, s.dataSeq
	})
	return nil
}

func (s *Session) updateIssueCommentBody(id int64, expected, next string) error {
	c, _, err := s.api().Issues.GetComment(s.ctx, s.prOwner, s.prRepo, id)
	if err != nil {
		return fmt.Errorf("github: get comment: %w", err)
	}
	if err := bodyConflict(c.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.api().Issues.UpdateComment(s.ctx, s.prOwner, s.prRepo, id, github.IssueCommentRequest{Body: next}); err != nil {
		return fmt.Errorf("github: edit comment: %w", err)
	}
	s.editData(func() {
		for i := range s.issueComments {
			if s.issueComments[i].ID == id {
				s.issueComments[i].Body = next
			}
		}
	})
	return nil
}

func (s *Session) updateReviewCommentBody(ctx context.Context, id int64, expected, next string) error {
	c, _, err := s.api().PullRequests.GetComment(ctx, s.prOwner, s.prRepo, id)
	if err != nil {
		return fmt.Errorf("github: get review comment: %w", err)
	}
	if err := bodyConflict(c.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.api().PullRequests.UpdateComment(ctx, s.prOwner, s.prRepo, id, github.UpdatePullRequestCommentRequest{Body: next}); err != nil {
		return fmt.Errorf("github: edit review comment: %w", err)
	}
	s.editData(func() {
		for i := range s.threads {
			for j := range s.threads[i].Comments {
				if s.threads[i].Comments[j].ID == id {
					s.threads[i].Comments[j].Body = next
				}
			}
		}
	})
	return nil
}

func (s *Session) updateReviewBody(id int64, expected, next string) error {
	r, _, err := s.api().PullRequests.GetReview(s.ctx, s.prOwner, s.prRepo, s.prNumber, id)
	if err != nil {
		return fmt.Errorf("github: get review: %w", err)
	}
	if err := bodyConflict(r.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.api().PullRequests.UpdateReview(s.ctx, s.prOwner, s.prRepo, s.prNumber, id, next); err != nil {
		return fmt.Errorf("github: update review: %w", err)
	}
	s.editData(func() {
		for i := range s.reviews {
			if s.reviews[i].ReviewID == id {
				s.reviews[i].Body = next
			}
		}
	})
	return nil
}

// DeleteComment deletes an issue comment or review comment on the loaded PR and drops it from the cache.
// kind is "issue_comment" or "review_comment". Submitted reviews can't be deleted on GitHub.
// Error prefixes: "validation:" — unknown kind; "github:" — API error.
func (s *Session) DeleteComment(kind string, id int64) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return err
	}

	switch kind {
	case "issue_comment":
		if _, err := s.api().Issues.DeleteComment(s.ctx, s.prOwner, s.prRepo, id); err != nil {
			return fmt.Errorf("github: delete comment: %w", err)
		}
		s.editData(func() {
			s.issueComments = slices.DeleteFunc(s.issueComments, func(c model.IssueCommentDTO) bool { return c.ID == id })
		})
	case "review_comment":
		if _, err := s.api().PullRequests.DeleteComment(s.ctx, s.prOwner, s.prRepo, id); err != nil {
			return fmt.Errorf("github: delete review comment: %w", err)
		}
		s.editData(func() {
			for i := range s.threads {
				s.threads[i].Comments = slices.DeleteFunc(s.threads[i].Comments, func(c model.ReviewCommentDTO) bool { return c.ID == id })
			}
			s.threads = slices.DeleteFunc(s.threads, func(t model.CommentThreadDTO) bool { return len(t.Comments) == 0 })
		})
	default:
		return fmt.Errorf("validation:unknown kind %q", kind)
	}

	logger.L.Info("DeleteComment complete", "kind", kind, "id", id)
	s.changed()
	return nil
}

// ResolveThread marks a review thread as resolved.
// threadRootID identifies the thread by its root comment's database ID.
// Error prefixes: "notfound:thread" — unknown thread; "github:" — API error.
func (s *Session) ResolveThread(threadRootID int64) error {
	return s.setResolved(threadRootID, true, ghapi.ResolveThread)
}

// UnresolveThread marks a review thread as unresolved.
// threadRootID identifies the thread by its root comment's database ID.
// Error prefixes: "notfound:thread" — unknown thread; "github:" — API error.
func (s *Session) UnresolveThread(threadRootID int64) error {
	return s.setResolved(threadRootID, false, ghapi.UnresolveThread)
}

// setResolved marks thread rootID resolved or not, on GitHub through send.
func (s *Session) setResolved(rootID int64, resolved bool, send func(context.Context, *http.Client, string) error) error {
	if err := s.HasThread(rootID); err != nil {
		return err
	}
	node, ok := s.threadNode(rootID)
	if !ok {
		return fmt.Errorf("notfound:thread %d", rootID)
	}
	if err := send(s.ctx, s.gitHubHTTP(), node); err != nil {
		return err
	}
	s.editData(func() {
		if i := s.threadIndex(rootID); i >= 0 {
			s.threads[i].Resolved = resolved
		}
		s.refreshReviewResolutionState()
	})
	logger.L.Info("review thread updated", "thread_root_id", rootID, "resolved", resolved)
	s.changed()
	return nil
}

// threadNode is thread rootID's GraphQL ID; ok is false when the thread isn't among those loaded.
func (s *Session) threadNode(rootID int64) (id string, ok bool) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if i := s.threadIndex(rootID); i >= 0 {
		return s.threads[i].NodeID, true
	}
	return "", false
}

// threadIndex is thread rootID's place in s.threads, -1 when it isn't there. Callers hold dataMu.
func (s *Session) threadIndex(rootID int64) int {
	return slices.IndexFunc(s.threads, func(t model.CommentThreadDTO) bool { return t.RootID == rootID })
}

// refreshReviewResolutionState counts each review's resolved threads again. Callers hold dataMu.
func (s *Session) refreshReviewResolutionState() {
	s.reviews = ghapi.DecorateReviewsWithThreadStatus(s.reviews, s.threads)
}
