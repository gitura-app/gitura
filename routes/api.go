package routes

import (
	"io/fs"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/account"
	"app/handlers/events"
	"app/handlers/oauth"
)

// API registers the server build's (spa is not nil) stateless routes under /api, for the desktop apps that
// follow it: what agents ask the user, and its events, for the app's access token (oauth.AppUser) alone. The
// desktop has none.
func API(spa fs.FS) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, _ *config.Config) {
		if spa == nil {
			return
		}
		route.Middleware(auth.Via(oauth.AppUser), auth.Authenticate{}, account.Throttle{}, account.SeenAt{}).Group(func(route *routing.Router) {
			route.Get("/events", events.Stream).Timeout(0)
			agentRoutes(route)
		})
	}
}
