package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// filterIgnoredThreads returns threads whose root comment author is not in ignored.
// Threads with no comments are always included.
func filterIgnoredThreads(threads []model.CommentThreadDTO, ignored map[string]struct{}) []model.CommentThreadDTO {
	filtered := make([]model.CommentThreadDTO, 0, len(threads))
	for _, t := range threads {
		if len(t.Comments) == 0 {
			filtered = append(filtered, t)
			continue
		}
		if _, ok := ignored[t.Comments[0].AuthorLogin]; !ok {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// filterIgnoredIssueComments returns general PR comments whose authors are not ignored.
func filterIgnoredIssueComments(comments []model.IssueCommentDTO, ignored map[string]struct{}) []model.IssueCommentDTO {
	filtered := make([]model.IssueCommentDTO, 0, len(comments))
	for _, c := range comments {
		if _, ok := ignored[c.AuthorLogin]; ok {
			continue
		}
		filtered = append(filtered, c)
	}
	return filtered
}

// filterIgnoredReviews returns reviews whose authors are not ignored.
func filterIgnoredReviews(reviews []model.ReviewDTO, ignored map[string]struct{}) []model.ReviewDTO {
	filtered := make([]model.ReviewDTO, 0, len(reviews))
	for _, r := range reviews {
		if _, ok := ignored[r.AuthorLogin]; ok {
			continue
		}
		filtered = append(filtered, r)
	}
	return filtered
}

// GetPROverview returns the pull request's overview.
// When includeResolvedReviews is false, reviews whose child conversations are all
// resolved are excluded. Empty reviews with no linked threads are always hidden.
// Error prefixes: as LoadPR's, which it calls first when needed.
func (s *Session) GetPROverview(includeResolvedReviews bool) (model.PROverviewDTO, error) {
	if err := s.ensureLoaded(); err != nil {
		return model.PROverviewDTO{}, err
	}
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	return s.overview(includeResolvedReviews), nil
}

// overview is GetPROverview's answer. Callers hold dataMu.
func (s *Session) overview(includeResolvedReviews bool) model.PROverviewDTO {
	reviews := make([]model.ReviewDTO, 0, len(s.reviews))
	numbers := make(map[int64]int)
	for _, review := range s.reviews {
		isVerdict := review.State == "APPROVED" || review.State == "CHANGES_REQUESTED"
		if strings.TrimSpace(review.Body) == "" && !review.HasThreads && !isVerdict {
			continue
		}
		numbers[review.ReviewID] = len(numbers) + 1
		if !includeResolvedReviews && review.AllThreadsResolved {
			continue
		}
		reviews = append(reviews, review)
	}
	return model.PROverviewDTO{
		Summary:         *s.prCache,
		GeneralComments: append([]model.IssueCommentDTO{}, s.issueComments...),
		Reviews:         reviews,
		ReviewNumbers:   numbers,
	}
}

// GetPRTimeline returns the pull request's commits, reviews and general comments for the timeline tab.
// Commits are fetched on first call and cached until the next LoadPR.
// Error prefixes: "auth:" — no client; "notfound:" — PR absent; "github:" — API error.
func (s *Session) GetPRTimeline() (model.PRTimelineDTO, error) {
	if s.ghClient() == nil {
		return model.PRTimelineDTO{}, fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return model.PRTimelineDTO{}, err
	}
	commits, err := s.loadCommits()
	if err != nil {
		return model.PRTimelineDTO{}, err
	}
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	overview := s.overview(true)
	return model.PRTimelineDTO{
		Commits:         commits,
		Reviews:         append([]model.ReviewDTO{}, s.reviews...),
		GeneralComments: overview.GeneralComments,
		ReviewNumbers:   overview.ReviewNumbers,
	}, nil
}

// loadCommits returns the pull request's commits, fetching them when the load since kept none.
func (s *Session) loadCommits() ([]model.CommitDTO, error) {
	s.dataMu.Lock()
	commits, pr := s.commits, s.prCache
	s.dataMu.Unlock()
	if commits != nil {
		return commits, nil
	}
	commits, err := ghapi.FetchCommits(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return nil, err
	}
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	if s.prCache == pr {
		s.commits = commits
	}
	return commits, nil
}

// countUnresolved returns the number of unresolved threads in the slice.
func countUnresolved(threads []model.CommentThreadDTO) int {
	n := 0
	for _, t := range threads {
		if !t.Resolved {
			n++
		}
	}
	return n
}

// CommitSuggestion applies the suggestion block in a review comment to the PR
// branch and creates a commit.
//
// commentID is the database ID of the comment that contains the suggestion, and seen its body as the user saw it: a
// reload by another tab or an agent may have brought in an edited one.
//
// Error prefixes: "auth:" — no client; "notfound:comment" — unknown comment; "conflict:" — the comment changed;
// "validation:" — not a suggestion; "github:conflict" — SHA conflict;
// "github:" — other API errors.
func (s *Session) CommitSuggestion(commentID int64, seen, commitMessage string) (model.SuggestionCommitResult, error) {
	if s.ghClient() == nil {
		return model.SuggestionCommitResult{}, fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return model.SuggestionCommitResult{}, err
	}
	comment, path, ok := s.findComment(commentID)
	if !ok {
		return model.SuggestionCommitResult{}, fmt.Errorf("notfound:comment %d", commentID)
	}
	if comment.Body != seen {
		return model.SuggestionCommitResult{}, fmt.Errorf("conflict: the suggestion was edited since you opened it; refresh to see it")
	}

	result, err := ghapi.CommitSuggestion(s.ctx, s.api(), s.prOwner, s.prRepo, s.summary().HeadBranch, path, comment, commitMessage)
	if err != nil {
		logger.L.Error("CommitSuggestion failed", "comment_id", commentID, "err", err)
		return model.SuggestionCommitResult{}, err
	}

	logger.L.Info("CommitSuggestion complete", "comment_id", commentID, "commit_sha", result.CommitSHA)
	s.changed()
	return result, nil
}

// findComment returns review comment id and the path of the file its thread is on.
func (s *Session) findComment(id int64) (comment model.ReviewCommentDTO, path string, ok bool) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	for _, t := range s.threads {
		for _, c := range t.Comments {
			if c.ID == id {
				return c, t.Path, true
			}
		}
	}
	return model.ReviewCommentDTO{}, "", false
}

// GetPRStack returns the pull requests of the GitHub stack this one is in, bottom first; none when it is in no stack.
// Error prefixes: as LoadPR's, which it calls first when needed; "notfound:" — the stack is gone.
func (s *Session) GetPRStack() ([]model.StackedPR, error) {
	if s.ghClient() == nil {
		return nil, fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return nil, err
	}
	s.dataMu.Lock()
	stack := s.prCache.StackNumber
	s.dataMu.Unlock()
	if stack == 0 {
		return []model.StackedPR{}, nil
	}
	return ghapi.FetchStack(s.ctx, s.api(), s.prOwner, s.prRepo, stack)
}

// MergePR merges the pull request with method "merge", "squash" or "rebase", at headSHA, the head the user looked
// at: another tab or an agent may have loaded a later one since. stack is what the user agreed to merge with it, as
// StackToMerge picks from GetPRStack: GitHub checks only this pull request's head, and refuses a stacked one without it.
// Error prefix: "auth:" — no client; "validation:" — no head; "conflict:" — the stack changed since; "github:" — API
// error, as when the head moved on.
func (s *Session) MergePR(method, headSHA string, stack []model.StackedPR) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if headSHA == "" {
		return fmt.Errorf("validation: name the head commit to merge")
	}
	merge := ghapi.MergePR
	if len(stack) > 0 {
		if err := s.checkStack(stack); err != nil {
			return err
		}
		merge = ghapi.MergeStackedPR
	}
	if err := merge(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber, headSHA, method); err != nil {
		return err
	}
	s.changed()
	return nil
}

// StackToMerge returns those of a stack that GitHub merges with pull request number: the open ones up to it.
func StackToMerge(stack []model.StackedPR, number int) []model.StackedPR {
	at := slices.IndexFunc(stack, func(p model.StackedPR) bool { return p.Number == number })
	return slices.DeleteFunc(slices.Clone(stack[:at+1]), func(p model.StackedPR) bool { return p.State != "open" })
}

// checkStack fails unless merging this pull request still merges exactly the agreed ones, at the heads they had.
func (s *Session) checkStack(agreed []model.StackedPR) error {
	stack, err := s.GetPRStack()
	if err != nil {
		return err
	}
	same := func(a, b model.StackedPR) bool { return a.Number == b.Number && a.HeadSHA == b.HeadSHA }
	if !slices.EqualFunc(agreed, StackToMerge(stack, s.prNumber), same) {
		return errors.New("conflict: this stack changed since it was listed. Close this and merge again to see what it holds")
	}
	return nil
}

// ClosePR closes the pull request without merging.
// Error prefix: "auth:" — no client; "github:" — API error.
func (s *Session) ClosePR() error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if err := ghapi.ClosePR(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber); err != nil {
		return err
	}
	s.changed()
	return nil
}
