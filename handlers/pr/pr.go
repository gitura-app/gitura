// Package pr answers the frontend's pull request review calls: the PR list, the loaded PR, its files, threads
// and pending review, and the avatar and markdown image proxies.
package pr

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/app"
	"app/internal/model"
)

// Index lists the open pull requests involving the user; a failed search is reported in the result's error.
func Index(r *web.Request) *web.Response {
	filters, err := r.Query[model.PRListFilters]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).ListOpenPRs(filters))
}

// SearchQuery is a pull request search.
type SearchQuery struct {
	Q string `json:"q"`
}

// Search runs a GitHub pull request search; a failed search is reported in the result's error.
func Search(r *web.Request) *web.Response {
	in, err := r.Query[SearchQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(ui.Workspace(r).SearchPRs(in.Q))
}

// Load fetches a pull request and makes it the one the other PR routes serve.
func Load(r *web.Request) *web.Response {
	number, err := r.PathInt("number")
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().LoadPR(r.PathValue("owner"), r.PathValue("repo"), int(number)))
}

// OverviewQuery says which reviews the overview lists.
type OverviewQuery struct {
	IncludeResolvedReviews bool `json:"include_resolved_reviews"`
}

// Overview returns the loaded PR's overview.
func Overview(r *web.Request) *web.Response {
	in, err := r.Query[OverviewQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().GetPROverview(in.IncludeResolvedReviews))
}

// Timeline returns the loaded PR's commits, reviews and general comments.
func Timeline(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).Review().GetPRTimeline())
}

// Suggestion is the commit message of an applied suggestion.
type Suggestion struct {
	CommitMessage string `json:"commit_message"`
}

// CommitSuggestion commits the suggestion in a review comment to the PR branch.
func CommitSuggestion(r *web.Request) *web.Response {
	id, err := r.PathInt("comment")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[Suggestion]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().CommitSuggestion(id, in.CommitMessage))
}

// Merge is how to merge the loaded PR.
type Merge struct {
	Method string `json:"method"`
}

// MergePR merges the loaded PR.
func MergePR(r *web.Request) *web.Response {
	in, err := r.JSON[Merge]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).Review().MergePR(in.Method))
}

// ClosePR closes the loaded PR without merging.
func ClosePR(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).Review().ClosePR())
}

// Asset serves the /__avatar and /__markdown-image proxies with the user's GitHub client.
func Asset(r *web.Request) *web.Response {
	return web.WrapHandler(app.AssetProxy(ui.Workspace(r)))(r)
}
