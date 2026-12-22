package review

import (
	"fmt"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/logger"
	"app/internal/model"
)

// PostImmediateComment posts a standalone inline comment immediately (not as a
// draft review comment). The comment is immediately visible on GitHub. A comment on a submodule
// file goes to the submodule's open PR when its lines are in that PR's diff, and otherwise to the
// loaded PR's conversation, quoting the file and lines.
// Error prefix: "auth:" — no client; "notfound:" — PR absent; "conflict:" — written against another head,
// or the submodule PR changed since it was loaded; "validation:" — Submodule is not a submodule the loaded PR has that file in; "github:" — API error.
func (s *Session) PostImmediateComment(comment model.DraftCommentDTO) (model.ReviewCommentDTO, error) {
	c, err := s.postImmediate(comment)
	if err == nil {
		s.changed()
	}
	return c, err
}

func (s *Session) postImmediate(comment model.DraftCommentDTO) (model.ReviewCommentDTO, error) {
	if err := s.lockLoaded(); err != nil {
		return model.ReviewCommentDTO{}, err
	}
	defer s.prMu.Unlock()
	sub, err := s.immediateSubmodule(comment)
	if err != nil {
		return model.ReviewCommentDTO{}, err
	}
	owner, repo, number, commit := s.prOwner, s.prRepo, s.prNumber, s.prCache.HeadSHA
	if sub != nil {
		if !s.toSubmodulePR(sub, comment) {
			return s.postFoldedComment(comment)
		}
		if err := s.recheckImmediate(sub, comment); err != nil {
			return model.ReviewCommentDTO{}, err
		}
		owner, repo, number, commit = sub.Owner, sub.Repo, sub.pr.GetNumber(), sub.pr.GetHead().GetSHA()
		comment.Path = sub.rel(comment.Path)
	}
	key := immediateKey{fmt.Sprintf("%s/%s#%d", owner, repo, number), commit, draftKey(comment)}
	created, err := s.postReviewComment(owner, repo, number, commit, comment, s.sendOnce(key))
	if sub != nil && hasPendingReview(err) {
		return model.ReviewCommentDTO{}, pendingReviewError(sub)
	}
	if err != nil {
		return model.ReviewCommentDTO{}, fmt.Errorf("github: post immediate comment: %w", err)
	}

	logger.L.Info("PostImmediateComment", "repo", owner+"/"+repo, "path", comment.Path, "line", comment.Line, "id", created.GetID())
	return model.ReviewCommentDTO{
		ID:           created.GetID(),
		Body:         created.GetBody(),
		AuthorLogin:  created.GetUser().GetLogin(),
		AuthorAvatar: created.GetUser().GetAvatarURL(),
		CreatedAt:    created.GetCreatedAt().UTC().Format("2006-01-02T15:04:05Z"),
		HTMLURL:      created.GetHTMLURL(),
	}, nil
}

// recheckImmediate reads sub's PR again before comment goes there, and refuses it when that PR no longer takes it.
func (s *Session) recheckImmediate(sub *prSubmodule, comment model.DraftCommentDTO) error {
	name := sub.prName()
	dropped, err := s.revalidateSubmodulePR(sub, false)
	if err != nil {
		return err
	}
	if dropped || !s.toSubmodulePR(sub, comment) {
		return fmt.Errorf("conflict: %s changed since it was loaded and no longer takes this comment there; nothing was posted, reload and try again", name)
	}
	return nil
}

// immediateSubmodule checks that comment can be posted now and returns the bump its file is in, nil for a
// file of the loaded PR. Callers hold prMu.
func (s *Session) immediateSubmodule(comment model.DraftCommentDTO) (*prSubmodule, error) {
	if err := s.checkCommentHead(comment); err != nil {
		return nil, err
	}
	if err := s.loadPRFiles(); err != nil {
		return nil, err
	}
	return s.commentSubmodule(comment)
}

// postReviewComment posts comment on its own, outside any review, on PR owner/repo#number at commit, through post.
func (s *Session) postReviewComment(owner, repo string, number int, commit string, comment model.DraftCommentDTO, post sender) (*github.PullRequestComment, error) {
	prComment := github.CreatePullRequestCommentRequest{
		Path:     comment.Path,
		Body:     comment.Body,
		CommitID: commit,
		Line:     &comment.Line,
		Side:     &comment.Side,
	}
	if comment.Line == 0 {
		subject := "file"
		prComment.Line, prComment.Side, prComment.SubjectType = nil, nil, &subject
	} else if comment.StartLine > 0 {
		prComment.StartLine = &comment.StartLine
		prComment.StartSide = &comment.StartSide
	}

	var created *github.PullRequestComment
	err := post(func(start time.Time) (string, bool, error) {
		c, err := s.postedReviewComment(owner, repo, number, prComment, start)
		created = c
		return c.GetHTMLURL(), c != nil, err
	}, func() (*github.Response, error) {
		c, resp, err := s.api().PullRequests.CreateComment(s.ctx, owner, repo, number, prComment)
		if err == nil {
			created = c
			s.markClaimed(false, c.GetID())
		}
		return resp, err
	})
	return created, err
}

// postFoldedComment posts a comment on a submodule file as a conversation comment on the loaded PR.
func (s *Session) postFoldedComment(comment model.DraftCommentDTO) (model.ReviewCommentDTO, error) {
	body := foldComments([]model.DraftCommentDTO{comment})
	key := immediateKey{where: fmt.Sprintf("%s/%s#%d", s.prOwner, s.prRepo, s.prNumber), comment: commentKey{body: body}}
	var created *github.IssueComment
	err := s.sendOnce(key)(func(start time.Time) (string, bool, error) {
		c, err := s.postedIssueComment(s.prOwner, s.prRepo, s.prNumber, body, start)
		created = c
		return c.GetHTMLURL(), c != nil, err
	}, func() (*github.Response, error) {
		c, resp, err := s.api().Issues.CreateComment(s.ctx, s.prOwner, s.prRepo, s.prNumber, github.IssueCommentRequest{Body: body})
		if err == nil {
			created = c
		}
		return resp, err
	})
	if err != nil {
		return model.ReviewCommentDTO{}, fmt.Errorf("github: post comment: %w", err)
	}
	logger.L.Info("PostImmediateComment: folded into the PR conversation", "path", comment.Path, "id", created.GetID())
	return model.ReviewCommentDTO{
		ID:           created.GetID(),
		Body:         created.GetBody(),
		AuthorLogin:  created.GetUser().GetLogin(),
		AuthorAvatar: created.GetUser().GetAvatarURL(),
		CreatedAt:    created.GetCreatedAt().UTC().Format("2006-01-02T15:04:05Z"),
		HTMLURL:      created.GetHTMLURL(),
	}, nil
}
