package routes

import (
	"go.laravel.com/routing"

	"app/handlers/inbox"
)

// inboxRoutes registers the inbox routes.
func inboxRoutes(route *routing.Router) {
	route.Get("/inbox/items", inbox.Index)
	route.Get("/inbox/items/{item}", inbox.Show)
	route.Get("/inbox/count", inbox.Count)
	route.Post("/inbox/items/{item}/respond", inbox.Respond)
	route.Post("/inbox/items/{item}/dismiss", inbox.Dismiss)
	route.Post("/inbox/items/{item}/stop", inbox.Stop)
}

// agentRoutes registers the routes of what agents ask the user: the inbox, guided reviews and design grills. The
// server build serves them under /ui to its tabs and under /api to desktop apps that follow it; a desktop app
// that follows a server forwards its own /ui ones there.
func agentRoutes(route *routing.Router) {
	inboxRoutes(route)
	guides(route)
	grillRoutes(route)
	proposalRoutes(route)
}
