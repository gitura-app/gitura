// Package preferences answers the frontend's calls for the user's preferences.
package preferences

import (
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
)

// IgnoredCommenters lists the logins whose comments the user hides.
func IgnoredCommenters(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetIgnoredCommenters())
}

// AddIgnoredCommenter hides a login's comments.
func AddIgnoredCommenter(r *web.Request) *web.Response {
	in, err := r.JSON[model.IgnoredCommenterDTO]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).AddIgnoredCommenter(in.Login))
}

// RemoveIgnoredCommenter shows a login's comments again.
func RemoveIgnoredCommenter(r *web.Request) *web.Response {
	return ui.Done(ui.Workspace(r).RemoveIgnoredCommenter(r.PathValue("login")))
}

// IgnoredPRs lists the repositories and pull requests the PR list hides.
func IgnoredPRs(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetIgnoredPRs())
}

// IgnoredPR names a repository ("owner/repo") or pull request ("owner/repo#12").
type IgnoredPR struct {
	Entry string `json:"entry"`
}

// IgnorePR hides a repository or pull request from the PR list and returns the saved list.
func IgnorePR(r *web.Request) *web.Response {
	in, err := r.JSON[IgnoredPR]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).IgnorePR(in.Entry))
}

// UnignorePR shows a repository or pull request in the PR list again and returns the saved list.
func UnignorePR(r *web.Request) *web.Response {
	in, err := r.Query[IgnoredPR]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).UnignorePR(in.Entry))
}

// Keybindings returns the user's shortcut overrides, keyed by action id.
func Keybindings(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetKeybindings())
}

// SetKeybindings replaces the user's shortcut overrides.
func SetKeybindings(r *web.Request) *web.Response {
	in, err := r.JSON[map[string]string]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SetKeybindings(in))
}

// Appearance returns the user's font, text size, theme and effects choices.
func Appearance(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetAppearance())
}

// SetAppearance replaces the user's appearance choices.
func SetAppearance(r *web.Request) *web.Response {
	in, err := r.JSON[model.AppearanceDTO]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SetAppearance(in))
}

// Toggles returns the user's on/off preferences, keyed by toggle id.
func Toggles(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).GetToggles())
}

// SetToggles replaces the user's on/off preferences.
func SetToggles(r *web.Request) *web.Response {
	in, err := r.JSON[map[string]bool]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(ui.Workspace(r).SetToggles(in))
}
