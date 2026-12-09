// Package routes registers gitura's HTTP routes.
package routes

import (
	"io/fs"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/me"
)

// UIPrefix starts every JSON route the frontend calls.
const UIPrefix = "/ui"

// Web returns the web routes: the frontend's JSON routes under UIPrefix and, when spa is not nil, the
// frontend itself for every other GET.
func Web(spa fs.FS) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, _ *config.Config) {
		route.Prefix(UIPrefix).Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/me", me.Show)
		})

		if spa == nil {
			route.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
			return
		}
		route.Fallback(web.WrapHandler(http.FileServerFS(spa)))
	}
}
