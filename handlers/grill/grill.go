// Package grill answers the frontend's design grill calls.
package grill

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
)

// TakeOpen returns the design grill an agent asked to show, once; "" when none.
func TakeOpen(r *web.Request) *web.Response {
	return web.JSON(ui.Workspace(r).TakeGrillOpen())
}

// Index lists the design grills, most recently changed first.
func Index(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).ListGrills())
}

// Show returns a grill with its questions, discussions, visual and staged changes.
func Show(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetGrill(r.PathValue("grill")))
}

// Destroy removes a grill.
func Destroy(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).DeleteGrill(r.PathValue("grill")))
}

// Stage adds the action in the body to what waits to be sent.
func Stage(r *web.Request) *web.Response {
	in, err := r.JSON[model.GrillAction]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).StageGrillAction(r.PathValue("grill"), in))
}

// Unstage drops one staged change.
func Unstage(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).UnstageGrillAction(r.PathValue("grill"), r.PathValue("action")))
}

// Discard drops every staged change on a question.
func Discard(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).DiscardGrillQuestion(r.PathValue("grill"), r.PathValue("question")))
}

// SendIn is what Send takes: whether to ask the agent to write the design doc and end the grill.
type SendIn struct {
	Finish bool `json:"finish"`
}

// Send sends the staged changes to the agent.
func Send(r *web.Request) *web.Response {
	in, err := r.JSON[SendIn]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SendGrill(r.PathValue("grill"), in.Finish))
}

// AskIn is the question Ask sends about a grill question.
type AskIn struct {
	Text string `json:"text"`
}

// Ask sends one question about a grill question to the agent at once.
func Ask(r *web.Request) *web.Response {
	in, err := r.JSON[AskIn]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).AskGrill(r.PathValue("grill"), r.PathValue("question"), in.Text))
}

// Explore asks the agent to compare a question's options.
func Explore(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).ExploreGrill(r.PathValue("grill"), r.PathValue("question")))
}

// Visualize asks the agent to draw the grill's visual, or redraw it.
func Visualize(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).VisualizeGrill(r.PathValue("grill")))
}

// SubagentIn is whether the agent should draw and research in a subagent.
type SubagentIn struct {
	On bool `json:"on"`
}

// Subagent records whether the agent should draw and research in a subagent.
func Subagent(r *web.Request) *web.Response {
	in, err := r.JSON[SubagentIn]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SetGrillSubagent(r.PathValue("grill"), in.On))
}

// Doc returns a grill's design doc as markdown, read from the desktop's disk.
func Doc(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GrillDoc(r.PathValue("grill")))
}
