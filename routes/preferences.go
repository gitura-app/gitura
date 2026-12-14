package routes

import (
	"go.laravel.com/routing"

	"app/handlers/preferences"
)

// Preferences registers the user's preferences under the /ui group.
func Preferences(route *routing.Router) {
	route.Get("/preferences/ignored-commenters", preferences.IgnoredCommenters)
	route.Post("/preferences/ignored-commenters", preferences.AddIgnoredCommenter)
	route.Delete("/preferences/ignored-commenters/{login}", preferences.RemoveIgnoredCommenter)
	route.Get("/preferences/ignored-prs", preferences.IgnoredPRs)
	route.Post("/preferences/ignored-prs", preferences.IgnorePR)
	route.Delete("/preferences/ignored-prs", preferences.UnignorePR)
	route.Get("/preferences/keybindings", preferences.Keybindings)
	route.Put("/preferences/keybindings", preferences.SetKeybindings)
	route.Get("/preferences/appearance", preferences.Appearance)
	route.Put("/preferences/appearance", preferences.SetAppearance)
	route.Get("/preferences/toggles", preferences.Toggles)
	route.Put("/preferences/toggles", preferences.SetToggles)
}
