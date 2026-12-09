package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
)

// API registers the stateless routes under /api, which authenticate with bearer tokens.
func API(_ *routing.Router, _ *config.Config) {}
