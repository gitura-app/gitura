package pr

import (
	"go.laravel.com/web"

	"app/handlers/ui"
)

// ThreadsQuery says whether resolved threads are listed.
type ThreadsQuery struct {
	IncludeResolved bool `json:"include_resolved"`
}

// Threads returns the loaded PR's review threads.
func Threads(r *web.Request) *web.Response {
	in, err := r.Query[ThreadsQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().GetCommentThreads(in.IncludeResolved))
}

// Reload fetches the loaded PR's threads and reviews again.
func Reload(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).Review().ReloadReviewActivity())
}

// Body is a comment's text.
type Body struct {
	Body string `json:"body"`
}

// Reply posts a reply to a thread, named by its root comment.
func Reply(r *web.Request) *web.Response {
	id, err := r.PathInt("thread")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[Body]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().ReplyToComment(id, in.Body))
}

// Edit replaces a body with Next while GitHub still holds Expected.
type Edit struct {
	Expected string `json:"expected"`
	Next     string `json:"next"`
}

// UpdateBody replaces the PR description or a comment body, named by kind and id, unless it changed on GitHub.
func UpdateBody(r *web.Request) *web.Response {
	id, err := r.PathInt("id")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[Edit]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().UpdateBodyIfUnchanged(r.PathValue("kind"), id, in.Expected, in.Next))
}

// DeleteComment deletes an issue or review comment.
func DeleteComment(r *web.Request) *web.Response {
	id, err := r.PathInt("id")
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).Review().DeleteComment(r.PathValue("kind"), id))
}

// Resolve marks a thread resolved.
func Resolve(r *web.Request) *web.Response {
	id, err := r.PathInt("thread")
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).Review().ResolveThread(id))
}

// Unresolve marks a thread unresolved.
func Unresolve(r *web.Request) *web.Response {
	id, err := r.PathInt("thread")
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).Review().UnresolveThread(id))
}
