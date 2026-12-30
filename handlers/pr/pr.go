// Package pr answers the frontend's pull request review calls: the PR list and statuses, each PR's files, threads
// and pending review, the local checkout's, and the avatar and markdown image proxies.
package pr

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/app"
	"app/internal/model"
	"app/internal/review"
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

// Handler answers a request about one pull request, or the local checkout, with its review engine.
type Handler func(r *web.Request, s *review.Session) *web.Response

// Of serves h for the pull request the path names.
func Of(h Handler) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		number, err := r.PathInt("number")
		if err != nil {
			return web.Fail(err)
		}
		id := model.PRID{Owner: r.PathValue("owner"), Repo: r.PathValue("repo"), Number: int(number)}
		var res *web.Response
		err = ui.Workspace(r).Reviews().With(id, func(s *review.Session) error {
			res = h(r, s)
			return nil
		})
		if err != nil {
			return ui.Fail(err)
		}
		return res
	}
}

// Local serves h for the local checkout of the review session the path names, while it is open.
func Local(h Handler) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		session, err := r.PathInt("session")
		if err != nil {
			return web.Fail(err)
		}
		local := ui.Workspace(r).Reviews().Local()
		if err := local.CheckLocal(session); err != nil {
			return ui.Fail(err)
		}
		return h(r, local)
	}
}

// Statuses answers the status of the pull requests a query names, and watches them when it asks to.
func Statuses(r *web.Request) *web.Response {
	in, err := r.JSON[model.PRStatusQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).PRStatuses(in))
}

// Load fetches the PR again.
func Load(_ *web.Request, s *review.Session) *web.Response {
	return ui.Reply(s.LoadPR())
}

// OverviewQuery says which reviews the overview lists.
type OverviewQuery struct {
	IncludeResolvedReviews bool `json:"include_resolved_reviews"`
}

// Overview returns the PR's overview.
func Overview(r *web.Request, s *review.Session) *web.Response {
	in, err := r.Query[OverviewQuery]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.GetPROverview(in.IncludeResolvedReviews))
}

// Timeline returns the PR's commits, reviews and general comments.
func Timeline(_ *web.Request, s *review.Session) *web.Response {
	return ui.Reply(s.GetPRTimeline())
}

// Stack returns the pull requests of the stack the PR is in.
func Stack(_ *web.Request, s *review.Session) *web.Response {
	return ui.Reply(s.GetPRStack())
}

// Suggestion is the commit message of an applied suggestion, and the comment holding it as the user saw it.
type Suggestion struct {
	Body          string `json:"body"`
	CommitMessage string `json:"commit_message"`
}

// CommitSuggestion commits the suggestion in a review comment to the PR branch.
func CommitSuggestion(r *web.Request, s *review.Session) *web.Response {
	id, err := r.PathInt("comment")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.JSON[Suggestion]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.CommitSuggestion(id, in.Body, in.CommitMessage))
}

// Merge is how to merge the PR.
type Merge struct {
	Method string `json:"method"`
	// HeadSHA is the head commit the user looked at, the only one merged.
	HeadSHA string `json:"head_sha"`
	// Stacked is whether the user saw the PR in a stack, so agreed to merge the open PRs below it too.
	Stacked bool `json:"stacked"`
}

// MergePR merges the PR.
func MergePR(r *web.Request, s *review.Session) *web.Response {
	in, err := r.JSON[Merge]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(s.MergePR(in.Method, in.HeadSHA, in.Stacked))
}

// ClosePR closes the PR without merging.
func ClosePR(_ *web.Request, s *review.Session) *web.Response {
	return ui.Done(s.ClosePR())
}

// Asset serves the /__avatar and /__markdown-image proxies with the user's GitHub client.
func Asset(r *web.Request) *web.Response {
	return web.WrapHandler(app.AssetProxy(ui.Workspace(r)))(r)
}
