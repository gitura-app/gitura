// Package bootstrap builds gitura's Laravel application for the server build, the console commands and the
// desktop window.
package bootstrap

import (
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/database/migrations"
	"app/internal/app"
	"app/models"
	"app/routes"
	"app/services"
)

// Options configures the server build and the console commands; spa is the built frontend, or nil.
func Options(spa fs.FS) laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web(spa),
			API:    routes.API,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			removeInputRewrites(m)
			m.Web.Append(auth.Session[models.User]{})
		},
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Services:   laravel.BuildServices(services.New),
	}
}

// Desktop configures the application the desktop window serves in-process, from vars alone, for window's
// frontend. The window is the only client and holds no cookies, so it has no session or CSRF check, and every
// request is the local user's.
func Desktop(vars map[string]string, window *app.App) laravel.Options {
	o := Options(nil)
	o.Env = config.NewEnv(vars)
	o.Services = laravel.BuildServices(services.Desktop(window))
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
