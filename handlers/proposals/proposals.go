// Package proposals answers the frontend's calls on the replies agents propose to review threads.
package proposals

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
)

// Filter picks proposals: those on one pull request when Number is set, and with one status when Status is.
type Filter struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Status string `json:"status"`
}

// Index lists the proposals a query picks, newest first.
func Index(r *web.Request) *web.Response {
	in, err := r.Query[Filter]()
	if err != nil {
		return web.Fail(err)
	}
	var pr *model.PRID
	if in.Number != 0 || in.Owner != "" || in.Repo != "" {
		pr = &model.PRID{Owner: in.Owner, Repo: in.Repo, Number: in.Number}
	}
	return ui.Reply(ui.Workspace(r).ListProposals(pr, in.Status))
}

// Post is the reply as the user left it, and whether to resolve its thread.
type Post struct {
	Body    string `json:"body"`
	Resolve bool   `json:"resolve"`
}

// Store posts a proposal to GitHub as the user's reply.
func Store(r *web.Request) *web.Response {
	in, err := r.JSON[Post]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).PostProposal(r.PathValue("proposal"), in.Body, in.Resolve))
}

// Destroy discards a proposal.
func Destroy(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).DiscardProposal(r.PathValue("proposal")))
}
