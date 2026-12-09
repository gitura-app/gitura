// Package routes registers gitura's HTTP routes.
package routes

import (
	"io/fs"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/events"
	"app/handlers/inbox"
	"app/handlers/me"
)

// UIPrefix starts every JSON route the frontend calls.
const UIPrefix = "/ui"

// Build tells the frontend which build serves it.
type Build struct {
	// Server is true for the server build, whose browser tabs have no Wails runtime.
	Server bool `json:"server"`
}

// Web returns the web routes: the frontend's JSON routes under UIPrefix and, in the server build (spa is not
// nil), the frontend itself for every other GET.
func Web(spa fs.FS) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, _ *config.Config) {
		route.Get(UIPrefix+"/build", func(*web.Request) *web.Response {
			return web.JSON(Build{Server: spa != nil})
		})
		Auth(route)
		if spa != nil {
			mcpConsent(route)
		}
		route.Prefix(UIPrefix).Middleware(auth.Authenticate{}, account.Throttle{}, account.SeenAt{}).Group(func(route *routing.Router) {
			route.Get("/me", me.Show)
			route.Get("/events", events.Stream).Timeout(0)

			route.Get("/inbox/items", inbox.Index)
			route.Get("/inbox/items/{item}", inbox.Show)
			route.Get("/inbox/count", inbox.Count)
			route.Post("/inbox/items/{item}/respond", inbox.Respond)
			route.Post("/inbox/items/{item}/dismiss", inbox.Dismiss)
			guides(route)
			grillRoutes(route, spa == nil)
			PR(route)
			Preferences(route)
			Account(route, spa != nil)
			if spa != nil {
				mcpSignIns(route)
			}
		})
		route.Middleware(auth.Authenticate{}).Group(PRAssets)

		if spa == nil {
			route.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
			return
		}
		route.Fallback(web.WrapHandler(http.FileServerFS(spa)))
	}
}
