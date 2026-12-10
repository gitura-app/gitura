package routes

import (
	"time"

	"go.laravel.com/routing"

	"app/handlers/pr"
)

// prTimeout outlasts the GitHub calls a PR route makes in turn, such as loading every thread of a big PR or
// submitting a review across submodule PRs.
const prTimeout = 5 * time.Minute

// PR registers the pull request review routes. Every route but Load and the list serves the PR the user's last
// Load made current.
func PR(route *routing.Router) {
	route = route.Timeout(prTimeout)
	route.Get("/prs", pr.Index)
	route.Get("/prs/search", pr.Search)
	route.Post("/prs/{owner}/{repo}/{number}/load", pr.Load)

	route.Get("/pr/overview", pr.Overview)
	route.Get("/pr/timeline", pr.Timeline)
	route.Post("/pr/merge", pr.MergePR)
	route.Post("/pr/close", pr.ClosePR)
	route.Post("/pr/comments/{comment}/suggestion", pr.CommitSuggestion)

	route.Get("/pr/files", pr.Files)
	route.Get("/pr/files/viewed", pr.Viewed)
	route.Post("/pr/files/viewed", pr.SetViewed)
	route.Get("/pr/files/head", pr.Head)
	route.Get("/pr/files/diff", pr.Diff)

	route.Get("/pr/threads", pr.Threads)
	route.Post("/pr/threads/reload", pr.Reload)
	route.Post("/pr/threads/{thread}/replies", pr.Reply)
	route.Post("/pr/threads/{thread}/resolve", pr.Resolve)
	route.Post("/pr/threads/{thread}/unresolve", pr.Unresolve)
	route.Put("/pr/bodies/{kind}/{id}", pr.UpdateBody)
	route.Delete("/pr/bodies/{kind}/{id}", pr.DeleteComment)

	route.Post("/pr/review/sync", pr.SyncReview)
	route.Post("/pr/review/drafts", pr.AddDraft)
	route.Put("/pr/review/drafts/{index}", pr.UpdateDraft)
	route.Delete("/pr/review/drafts/{index}", pr.DeleteDraft)
	route.Get("/pr/review/submodules", pr.SubmoduleDrafts)
	route.Post("/pr/review/submit", pr.Submit)
	route.Delete("/pr/review", pr.DiscardReview)
	route.Post("/pr/comments", pr.PostComment)
}

// PRAssets registers the avatar and markdown image proxies the frontend's images load through. The desktop
// window's asset middleware answers these paths before they reach the application.
func PRAssets(route *routing.Router) {
	route.Get("/__avatar", pr.Asset)
	route.Get("/__markdown-image", pr.Asset)
}
