package pr

import (
	"errors"

	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
	"app/internal/review"
)

// SyncReview restores the user's pending review on the PR from GitHub.
func SyncReview(_ *web.Request, s *review.Session) *web.Response {
	return ui.Reply(s.SyncPendingReview())
}

// localSession is the local review session r's path names, 0 on a pull request's route.
func localSession(r *web.Request) (int64, error) {
	if r.PathValue("session") == "" {
		return 0, nil
	}
	return r.PathInt("session")
}

// AddDraft adds a comment to the pending review.
func AddDraft(r *web.Request, s *review.Session) *web.Response {
	in, err := r.JSON[model.DraftCommentDTO]()
	if err != nil {
		return web.Fail(err)
	}
	// Checked again under the engine's lock, so a checkout opened meanwhile doesn't get the draft.
	if in.Session, err = localSession(r); err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.AddDraftComment(in))
}

// DraftEdit replaces a draft's body with Body while it still reads Expected.
type DraftEdit struct {
	Expected string `json:"expected"`
	Body     string `json:"body"`
}

// UpdateDraft replaces the body of the pending draft at an index.
func UpdateDraft(r *web.Request, s *review.Session) *web.Response {
	index, err := r.PathInt("index")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[DraftEdit]()
	if err != nil {
		return web.Fail(err)
	}
	session, err := localSession(r)
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.UpdateDraftComment(session, int(index), in.Expected, in.Body))
}

// DraftRemoval removes a draft while it still reads Expected.
type DraftRemoval struct {
	Expected string `json:"expected"`
}

// DeleteDraft removes the pending draft at an index.
func DeleteDraft(r *web.Request, s *review.Session) *web.Response {
	index, err := r.PathInt("index")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[DraftRemoval]()
	if err != nil {
		return web.Fail(err)
	}
	session, err := localSession(r)
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.DeleteDraftComment(session, int(index), in.Expected))
}

// PostComment posts an inline comment at once, outside the pending review.
func PostComment(r *web.Request, s *review.Session) *web.Response {
	in, err := r.JSON[model.DraftCommentDTO]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.PostImmediateComment(in))
}

// Submit submits the pending review.
func Submit(r *web.Request, s *review.Session) *web.Response {
	in, err := r.JSON[model.ReviewSubmitRequest]()
	if err != nil {
		return web.Fail(err)
	}
	if in.HeadSHA == "" {
		return ui.Fail(errors.New("validation: head_sha must name the commit the review is about"))
	}
	return ui.Reply(s.SubmitReview(in))
}

// DiscardReview drops the pending review, here and on GitHub.
func DiscardReview(r *web.Request, s *review.Session) *web.Response {
	session, err := localSession(r)
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(s.DiscardPendingReview(session))
}

// SubmoduleDraftsQuery says whether a failed submodule PR lookup is retried now.
type SubmoduleDraftsQuery struct {
	Retry bool `json:"retry"`
}

// SubmoduleDrafts says where each submodule's pending drafts can go.
func SubmoduleDrafts(r *web.Request, s *review.Session) *web.Response {
	in, err := r.Query[SubmoduleDraftsQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.SubmoduleDrafts(in.Retry))
}
