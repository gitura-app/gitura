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

// AddDraft adds a comment to the pending review.
func AddDraft(r *web.Request, s *review.Session) *web.Response {
	in, err := r.JSON[model.DraftCommentDTO]()
	if err != nil {
		return web.Fail(err)
	}
	// Checked again under the engine's lock, so a checkout opened meanwhile doesn't get the draft.
	in.Session = 0
	if r.PathValue("session") != "" {
		if in.Session, err = r.PathInt("session"); err != nil {
			return web.Fail(err)
		}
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
	return ui.Reply(s.UpdateDraftComment(int(index), in.Expected, in.Body))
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
	return ui.Reply(s.DeleteDraftComment(int(index), in.Expected))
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
func DiscardReview(_ *web.Request, s *review.Session) *web.Response {
	return ui.Done(s.DiscardPendingReview())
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
