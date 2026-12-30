package routes

import (
	"time"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/pr"
)

// prTimeout outlasts the GitHub calls a PR route makes in turn, such as loading every thread of a big PR or
// submitting a review across submodule PRs.
const prTimeout = 5 * time.Minute

// PR registers the pull request review routes. Each names its PR, which it loads first when nothing has yet.
func PR(route *routing.Router) {
	route = route.Timeout(prTimeout)
	route.Get("/prs", pr.Index)
	route.Get("/prs/search", pr.Search)
	route.Post("/prs/status", pr.Statuses)
	route.Prefix("/prs/{owner}/{repo}/{number}").Group(func(route *routing.Router) {
		route.Post("/load", pr.Of(pr.Load))
		route.Get("/overview", pr.Of(pr.Overview))
		route.Get("/timeline", pr.Of(pr.Timeline))
		route.Get("/stack", pr.Of(pr.Stack))
		route.Post("/merge", pr.Of(pr.MergePR))
		route.Post("/close", pr.Of(pr.ClosePR))
		route.Post("/comments", pr.Of(pr.PostComment))
		route.Post("/comments/{comment}/suggestion", pr.Of(pr.CommitSuggestion))

		route.Get("/files/head", pr.Of(pr.Head))

		route.Get("/threads", pr.Of(pr.Threads))
		route.Post("/threads/reload", pr.Of(pr.Reload))
		route.Post("/threads/{thread}/replies", pr.Of(pr.Reply))
		route.Post("/threads/{thread}/resolve", pr.Of(pr.Resolve))
		route.Post("/threads/{thread}/unresolve", pr.Of(pr.Unresolve))
		route.Put("/bodies/{kind}/{id}", pr.Of(pr.UpdateBody))
		route.Delete("/bodies/{kind}/{id}", pr.Of(pr.DeleteComment))

		route.Get("/review/submodules", pr.Of(pr.SubmoduleDrafts))
		route.Post("/review/submit", pr.Of(pr.Submit))
		changes(route, pr.Of)
	})
}

// LocalReview registers the routes of a local checkout under review, which only the desktop has.
func LocalReview(route *routing.Router) {
	route.Timeout(prTimeout).Prefix("/local/{session}").Group(func(route *routing.Router) { changes(route, pr.Local) })
}

// changes registers what a pull request and a local checkout share: the changed files and the pending review.
func changes(route *routing.Router, of func(pr.Handler) func(*web.Request) *web.Response) {
	route.Get("/files", of(pr.Files))
	route.Get("/files/viewed", of(pr.Viewed))
	route.Post("/files/viewed", of(pr.SetViewed))
	route.Get("/files/diff", of(pr.Diff))

	route.Post("/review/sync", of(pr.SyncReview))
	route.Post("/review/drafts", of(pr.AddDraft))
	route.Put("/review/drafts/{index}", of(pr.UpdateDraft))
	route.Delete("/review/drafts/{index}", of(pr.DeleteDraft))
	route.Delete("/review", of(pr.DiscardReview))
}

// PRAssets registers the avatar and markdown image proxies the frontend's images load through; the desktop window
// forwards these paths here (app.Configure).
func PRAssets(route *routing.Router) {
	route.Get("/__avatar", pr.Asset)
	route.Get("/__markdown-image", pr.Asset)
}
