package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// GetCommentThreads returns the cached review threads for the loaded PR.
// When includeResolved is false, resolved threads are excluded.
// Returns "notfound:" error if no PR has been loaded yet.
func (s *Session) GetCommentThreads(includeResolved bool) ([]model.CommentThreadDTO, error) {
	if s.prCache == nil {
		return nil, fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	if includeResolved {
		return s.threads, nil
	}
	result := make([]model.CommentThreadDTO, 0, len(s.threads))
	for _, t := range s.threads {
		if !t.Resolved {
			result = append(result, t)
		}
	}
	return result, nil
}

// ReloadReviewActivity re-fetches review threads and submitted reviews for the
// loaded PR so newly posted comments and reviews appear. Returns all threads, resolved included.
// Error prefixes: "auth:" — no client; "notfound:" — no PR loaded; "github:" — API error.
func (s *Session) ReloadReviewActivity() ([]model.CommentThreadDTO, error) {
	if s.ghClient() == nil {
		return nil, fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return nil, fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	owner, repo, number := s.prOwner, s.prRepo, s.prNumber
	threads, err := ghapi.FetchReviewThreads(
		s.ctx, s.gitHubHTTP(), owner, repo, number, nil,
	)
	if err != nil {
		return nil, err
	}
	reviews, err := ghapi.FetchReviews(s.ctx, s.ghClient(), owner, repo, number)
	if err != nil {
		return nil, err
	}
	if !s.isLoadedPR(owner, repo, number) {
		return nil, fmt.Errorf("notfound: pull request changed during reload")
	}
	ignoredSet := s.ignoredLogins()
	s.threads = filterIgnoredThreads(threads, ignoredSet)
	s.reviews = ghapi.DecorateReviewsWithThreadStatus(filterIgnoredReviews(reviews, ignoredSet), s.threads)
	return s.threads, nil
}

// ReplyToComment posts a reply to an existing review thread.
// threadRootID identifies the thread by its root comment's database ID.
// Returns the new ReviewCommentDTO on success and appends it to the cached thread.
// Error prefixes: "validation:" — empty body; "notfound:thread" — unknown thread; "github:" — API error.
func (s *Session) ReplyToComment(threadRootID int64, body string) (model.ReviewCommentDTO, error) {
	if strings.TrimSpace(body) == "" {
		return model.ReviewCommentDTO{}, fmt.Errorf("validation:body required")
	}
	if s.ghClient() == nil {
		return model.ReviewCommentDTO{}, fmt.Errorf("auth: not authenticated")
	}

	if s.threadIndex(threadRootID) == -1 {
		return model.ReviewCommentDTO{}, fmt.Errorf("notfound:thread %d", threadRootID)
	}

	comment, _, err := s.ghClient().PullRequests.CreateCommentInReplyTo(s.ctx, s.prOwner, s.prRepo, s.prNumber, body, threadRootID)
	if err != nil {
		return model.ReviewCommentDTO{}, fmt.Errorf("github: create comment: %w", err)
	}

	dto := model.ReviewCommentDTO{
		ID:           comment.GetID(),
		InReplyToID:  threadRootID,
		ReviewID:     comment.GetPullRequestReviewID(),
		Body:         comment.GetBody(),
		AuthorLogin:  comment.GetUser().GetLogin(),
		AuthorAvatar: comment.GetUser().GetAvatarURL(),
		CreatedAt:    comment.GetCreatedAt().UTC().Format("2006-01-02T15:04:05Z"),
		IsSuggestion: strings.Contains(comment.GetBody(), "```suggestion"),
	}

	// Re-find the thread: ReloadReviewActivity may have replaced s.threads during the API call.
	if i := s.threadIndex(threadRootID); i >= 0 {
		s.threads[i].Comments = append(s.threads[i].Comments, dto)
	}

	logger.L.Info("ReplyToComment complete", "thread_root_id", threadRootID, "new_comment_id", dto.ID)
	return dto, nil
}

// UpdateBodyIfUnchanged replaces the PR description or a comment body with next, but only
// while GitHub still holds expected, so a stale view can't overwrite someone else's edit.
// kind is "pr_body", "issue_comment", "review_comment" or "review"; id is ignored for "pr_body".
// Error prefixes: "conflict:" — the body changed on GitHub; "github:" — API error.
func (s *Session) UpdateBodyIfUnchanged(kind string, id int64, expected, next string) (string, error) {
	if s.ghClient() == nil {
		return "", fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return "", fmt.Errorf("notfound: no PR loaded")
	}

	var err error
	switch kind {
	case "pr_body":
		err = s.updatePRBody(expected, next)
	case "issue_comment":
		err = s.updateIssueCommentBody(id, expected, next)
	case "review_comment":
		err = s.updateReviewCommentBody(id, expected, next)
	case "review":
		err = s.updateReviewBody(id, expected, next)
	default:
		return "", fmt.Errorf("validation:unknown kind %q", kind)
	}
	if err != nil {
		return "", err
	}

	logger.L.Info("UpdateBodyIfUnchanged complete", "kind", kind, "id", id)
	return next, nil
}

func bodyConflict(current, expected string) error {
	if current != expected {
		return fmt.Errorf("conflict: this comment changed on GitHub; refresh to see the latest")
	}
	return nil
}

func (s *Session) updatePRBody(expected, next string) error {
	pr, _, err := s.ghClient().PullRequests.Get(s.ctx, s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return fmt.Errorf("github: get pull request: %w", err)
	}
	if err := bodyConflict(pr.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.ghClient().PullRequests.Edit(s.ctx, s.prOwner, s.prRepo, s.prNumber, &github.PullRequest{Body: &next}); err != nil {
		return fmt.Errorf("github: edit pull request: %w", err)
	}
	s.prCache.Body = next
	return nil
}

func (s *Session) updateIssueCommentBody(id int64, expected, next string) error {
	c, _, err := s.ghClient().Issues.GetComment(s.ctx, s.prOwner, s.prRepo, id)
	if err != nil {
		return fmt.Errorf("github: get comment: %w", err)
	}
	if err := bodyConflict(c.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.ghClient().Issues.UpdateComment(s.ctx, s.prOwner, s.prRepo, id, github.IssueCommentRequest{Body: next}); err != nil {
		return fmt.Errorf("github: edit comment: %w", err)
	}
	for i := range s.issueComments {
		if s.issueComments[i].ID == id {
			s.issueComments[i].Body = next
		}
	}
	return nil
}

func (s *Session) updateReviewCommentBody(id int64, expected, next string) error {
	c, _, err := s.ghClient().PullRequests.GetComment(s.ctx, s.prOwner, s.prRepo, id)
	if err != nil {
		return fmt.Errorf("github: get review comment: %w", err)
	}
	if err := bodyConflict(c.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.ghClient().PullRequests.UpdateComment(s.ctx, s.prOwner, s.prRepo, id, github.UpdatePullRequestCommentRequest{Body: next}); err != nil {
		return fmt.Errorf("github: edit review comment: %w", err)
	}
	for i := range s.threads {
		for j := range s.threads[i].Comments {
			if s.threads[i].Comments[j].ID == id {
				s.threads[i].Comments[j].Body = next
			}
		}
	}
	return nil
}

func (s *Session) updateReviewBody(id int64, expected, next string) error {
	r, _, err := s.ghClient().PullRequests.GetReview(s.ctx, s.prOwner, s.prRepo, s.prNumber, id)
	if err != nil {
		return fmt.Errorf("github: get review: %w", err)
	}
	if err := bodyConflict(r.GetBody(), expected); err != nil {
		return err
	}
	if _, _, err = s.ghClient().PullRequests.UpdateReview(s.ctx, s.prOwner, s.prRepo, s.prNumber, id, next); err != nil {
		return fmt.Errorf("github: update review: %w", err)
	}
	for i := range s.reviews {
		if s.reviews[i].ReviewID == id {
			s.reviews[i].Body = next
		}
	}
	return nil
}

// DeleteComment deletes an issue comment or review comment on the loaded PR and drops it from the cache.
// kind is "issue_comment" or "review_comment". Submitted reviews can't be deleted on GitHub.
// Error prefixes: "validation:" — unknown kind; "github:" — API error.
func (s *Session) DeleteComment(kind string, id int64) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return fmt.Errorf("notfound: no PR loaded")
	}

	switch kind {
	case "issue_comment":
		if _, err := s.ghClient().Issues.DeleteComment(s.ctx, s.prOwner, s.prRepo, id); err != nil {
			return fmt.Errorf("github: delete comment: %w", err)
		}
		s.issueComments = slices.DeleteFunc(s.issueComments, func(c model.IssueCommentDTO) bool { return c.ID == id })
	case "review_comment":
		if _, err := s.ghClient().PullRequests.DeleteComment(s.ctx, s.prOwner, s.prRepo, id); err != nil {
			return fmt.Errorf("github: delete review comment: %w", err)
		}
		for i := range s.threads {
			s.threads[i].Comments = slices.DeleteFunc(s.threads[i].Comments, func(c model.ReviewCommentDTO) bool { return c.ID == id })
		}
		s.threads = slices.DeleteFunc(s.threads, func(t model.CommentThreadDTO) bool { return len(t.Comments) == 0 })
	default:
		return fmt.Errorf("validation:unknown kind %q", kind)
	}

	logger.L.Info("DeleteComment complete", "kind", kind, "id", id)
	return nil
}

// ResolveThread marks a review thread as resolved.
// threadRootID identifies the thread by its root comment's database ID.
// Error prefixes: "notfound:thread" — unknown thread; "github:" — API error.
func (s *Session) ResolveThread(threadRootID int64) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}

	threadIdx := -1
	for i, t := range s.threads {
		if t.RootID == threadRootID {
			threadIdx = i
			break
		}
	}
	if threadIdx == -1 {
		return fmt.Errorf("notfound:thread %d", threadRootID)
	}

	nodeID := s.threads[threadIdx].NodeID
	httpClient := s.gitHubHTTP()
	if err := ghapi.ResolveThread(s.ctx, httpClient, nodeID); err != nil {
		return err
	}

	if i := s.threadIndex(threadRootID); i >= 0 {
		s.threads[i].Resolved = true
	}
	s.refreshReviewResolutionState()
	logger.L.Info("ResolveThread complete", "thread_root_id", threadRootID)
	return nil
}

// UnresolveThread marks a review thread as unresolved.
// threadRootID identifies the thread by its root comment's database ID.
// Error prefixes: "notfound:thread" — unknown thread; "github:" — API error.
func (s *Session) UnresolveThread(threadRootID int64) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}

	threadIdx := -1
	for i, t := range s.threads {
		if t.RootID == threadRootID {
			threadIdx = i
			break
		}
	}
	if threadIdx == -1 {
		return fmt.Errorf("notfound:thread %d", threadRootID)
	}

	nodeID := s.threads[threadIdx].NodeID
	httpClient := s.gitHubHTTP()
	if err := ghapi.UnresolveThread(s.ctx, httpClient, nodeID); err != nil {
		return err
	}

	if i := s.threadIndex(threadRootID); i >= 0 {
		s.threads[i].Resolved = false
	}
	s.refreshReviewResolutionState()
	logger.L.Info("UnresolveThread complete", "thread_root_id", threadRootID)
	return nil
}

func (s *Session) threadIndex(rootID int64) int {
	for i, t := range s.threads {
		if t.RootID == rootID {
			return i
		}
	}
	return -1
}

func (s *Session) refreshReviewResolutionState() {
	s.reviews = ghapi.DecorateReviewsWithThreadStatus(s.reviews, s.threads)
}
