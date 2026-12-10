// Package inbox answers the frontend's inbox calls.
package inbox

import (
	"go.laravel.com/web"

	"app/handlers/ui"
)

// Index lists the inbox items, newest post first, without their logs.
func Index(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).ListInboxItems())
}

// Show returns an item with its log.
func Show(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetInboxItem(r.PathValue("item")))
}

// Count returns how many items wait on the user.
func Count(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).CountOpenInboxItems())
}

// Response is the user's answer to an item: an action, free text, or both.
type Response struct {
	ActionID string `json:"action_id"`
	Text     string `json:"text"`
}

// Respond sends the user's response to the item's agent and returns the item.
func Respond(r *web.Request) *web.Response {
	in, err := r.JSON[Response]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).RespondInboxItem(r.PathValue("item"), in.ActionID, in.Text))
}

// Dismiss marks an item done without sending its agent anything.
func Dismiss(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).DismissInboxItem(r.PathValue("item")))
}

// Stop stops the reply command an agent's machine runs, or is yet to run, for the item.
func Stop(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).StopInboxReply(r.PathValue("item")))
}
