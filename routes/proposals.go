package routes

import (
	"go.laravel.com/routing"

	"app/handlers/proposals"
)

func proposalRoutes(route *routing.Router) {
	route.Get("/proposals", proposals.Index)
	// Posting loads the pull request, which can take as long as opening it.
	route.Post("/proposals/{proposal}/post", proposals.Store).Timeout(prTimeout)
	route.Delete("/proposals/{proposal}", proposals.Destroy)
}
