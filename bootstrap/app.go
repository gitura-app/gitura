// Package bootstrap builds gitura's Laravel application for the server build, the console commands and the
// desktop window.
package bootstrap

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/internal/app"
	"app/models"
	"app/routes"
	"app/services"
)

// Options configures the server build and the console commands; spa is the built frontend, or nil, and landing
// the page guests see at /, or nil.
func Options(spa fs.FS, landing []byte) laravel.Options {
	var proxies []string
	return laravel.Options{
		Configure: func(_ *config.Config, env *config.Env) {
			proxies = env.List("TRUSTED_PROXIES")
		},
		Routes: laravel.Routes{
			Web:    routes.Web(spa, landing),
			API:    routes.API(spa),
			Bare:   routes.MCP(spa),
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			removeInputRewrites(m)
			// Unset keeps Laravel's own default, which trusts the calling proxy on Laravel Cloud.
			if len(proxies) > 0 {
				m.TrustedProxies = proxies
			}
			m.Web.Append(auth.Session[models.User]{})
		},
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Migrations: migrations.All,
		Services:   laravel.BuildServices(services.New),
		Commands:   commands.All,
		Schedule:   commands.Schedule,
		Errors:     web.Errors{Render: renderError},
	}
}

// renderError words a rate limit's 429 for the frontend, which shows the message as it is.
func renderError(r *web.Request, err error) *web.Response {
	tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err)
	if !ok || !r.ExpectsJSON() {
		return nil
	}
	wait := "1 second"
	if seconds := int(math.Ceil(tooMany.RetryAfter.Seconds())); seconds > 1 {
		wait = fmt.Sprintf("%d seconds", seconds)
	}
	return web.JSON(map[string]string{
		"message": "You're sending requests too fast. Try again in " + wait + ".",
	}).WithStatus(http.StatusTooManyRequests)
}

// Desktop configures the application the desktop window serves in-process, from vars alone, for window's
// frontend. The window is the only client and holds no cookies, so it has no session or CSRF check, and every
// request is the local user's.
func Desktop(vars map[string]string, window *app.App) laravel.Options {
	return local(vars, services.Desktop(window))
}

func local(vars map[string]string, build func(*config.Env, *laravel.App) services.Services) laravel.Options {
	o := Options(nil, nil)
	o.Env = config.NewEnv(vars)
	o.Services = laravel.BuildServices(build)
	o.Middleware = func(m *laravel.Middleware, _ *config.Config) {
		removeInputRewrites(m)
		m.Remove(middleware.TrustHosts{})
		m.Remove(middleware.EncryptCookies{})
		m.Remove(middleware.StartSession{})
		m.Remove(middleware.ValidateCSRFToken{})
		m.Web.Append(auth.Via(localUser))
	}
	return o
}

// removeInputRewrites keeps request bodies as sent: review comments and inbox replies keep their
// whitespace, and an empty string stays a string.
func removeInputRewrites(m *laravel.Middleware) {
	m.Remove(middleware.TrimStrings{})
	m.Remove(middleware.ConvertEmptyStrings{})
}

func localUser(r *web.Request) (*models.User, error) {
	return models.LocalUser(r)
}
