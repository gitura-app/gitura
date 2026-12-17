package pr

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
)

// SyncReview restores the user's pending review on the loaded PR from GitHub.
func SyncReview(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).Review().SyncPendingReview())
}

// AddDraft adds a comment to the pending review.
func AddDraft(r *web.Request) *web.Response {
	in, err := r.JSON[model.DraftCommentDTO]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().AddDraftComment(in))
}

// DraftEdit replaces a draft's body with Body while it still reads Expected.
type DraftEdit struct {
	Expected string `json:"expected"`
	Body     string `json:"body"`
}

// UpdateDraft replaces the body of the pending draft at an index.
func UpdateDraft(r *web.Request) *web.Response {
	index, err := r.PathInt("index")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[DraftEdit]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().UpdateDraftComment(int(index), in.Expected, in.Body))
}

// DraftRemoval removes a draft while it still reads Expected.
type DraftRemoval struct {
	Expected string `json:"expected"`
}

// DeleteDraft removes the pending draft at an index.
func DeleteDraft(r *web.Request) *web.Response {
	index, err := r.PathInt("index")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[DraftRemoval]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().DeleteDraftComment(int(index), in.Expected))
}

// PostComment posts an inline comment at once, outside the pending review.
func PostComment(r *web.Request) *web.Response {
	in, err := r.JSON[model.DraftCommentDTO]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().PostImmediateComment(in))
}

// Submit submits the pending review.
func Submit(r *web.Request) *web.Response {
	in, err := r.JSON[model.ReviewSubmitRequest]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().SubmitReview(in))
}

// DiscardReview drops the pending review, here and on GitHub.
func DiscardReview(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).Review().DiscardPendingReview())
}

// SubmoduleDraftsQuery says whether a failed submodule PR lookup is retried now.
type SubmoduleDraftsQuery struct {
	Retry bool `json:"retry"`
}

// SubmoduleDrafts says where each submodule's pending drafts can go.
func SubmoduleDrafts(r *web.Request) *web.Response {
	in, err := r.Query[SubmoduleDraftsQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().SubmoduleDrafts(in.Retry))
}
