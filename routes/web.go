// Package routes registers gitura's HTTP routes.
package routes

import (
	"io/fs"
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/events"
	"app/handlers/me"
	"app/handlers/ui"
	"app/models"
)

// UIPrefix starts every JSON route the frontend calls.
const UIPrefix = "/ui"

// Build tells the frontend which build serves it.
type Build struct {
	// Server is true for the server build, whose browser tabs have no Wails runtime.
	Server bool `json:"server"`
}

// devRoutes registers the routes of a `dev`-tagged build, such as signing in without GitHub.
var devRoutes = func(*routing.Router, *config.Config) {}

// Web returns the web routes: the frontend's JSON routes under UIPrefix and, in the server build (spa is not
// nil), the frontend itself for every other GET, with the landing page, when given, for guests at /.
func Web(spa fs.FS, landing []byte) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, cfg *config.Config) {
		route.Get(UIPrefix+"/build", func(*web.Request) *web.Response {
			return web.JSON(Build{Server: spa != nil})
		})
		Auth(route)
		if spa != nil {
			mcpConsent(route)
			devRoutes(route, cfg)
		}
		route.Prefix(UIPrefix).Middleware(auth.Authenticate{}, account.Throttle{}, account.SeenAt{}).Group(func(route *routing.Router) {
			route.Get("/me", me.Show)
			route.Get("/events", events.Stream).Timeout(0)
			if spa == nil {
				route.Middleware(ui.FollowServer{}).Group(agentRoutes)
			} else {
				agentRoutes(route)
			}
			PR(route)
			if spa == nil {
				LocalReview(route)
			}
			Preferences(route)
			Account(route, spa != nil)
			Push(route, spa != nil)
			if spa != nil {
				mcpSignIns(route)
			}
		})
		route.Middleware(auth.Authenticate{}).Group(PRAssets)

		if spa == nil {
			route.Fallback(func(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) })
			return
		}
		files := web.WrapHandler(http.FileServerFS(spa))
		if landing != nil {
			page := landingPage(landing)
			route.Get("/", func(r *web.Request) *web.Response {
				// The SPA tells a waitlisted guest so (signin.WaitlistURL).
				if r.User[models.User]() == nil && !r.URL.Query().Has("waitlisted") {
					return web.HTML(page)
				}
				return files(r)
			})
		}
		route.Fallback(files)
	}
}

// landingSite hosts the landing page's media, which the server build doesn't embed.
const landingSite = "https://gitura-app.github.io/"

// landingPage marks the landing page as served by a gitura server, which swaps its downloads for sign-in, and
// points its media at landingSite.
func landingPage(html []byte) string {
	return strings.NewReplacer(
		`<html lang="en">`, `<html lang="en" data-server>`,
		`="media/`, `="`+landingSite+`media/`,
	).Replace(string(html))
}
