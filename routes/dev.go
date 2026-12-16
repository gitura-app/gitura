//go:build dev

package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/signin"
)

func init() {
	authState = signin.DevState
	devRoutes = func(route *routing.Router, cfg *config.Config) {
		if cfg.App.Env == config.Local {
			route.Get("/auth/dev/login", signin.DevLogin)
		}
	}
}
