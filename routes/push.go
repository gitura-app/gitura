package routes

import (
	"go.laravel.com/routing"

	"app/handlers/push"
)

// Push registers subscribing to web push, which only the server build has.
func Push(route *routing.Router, server bool) {
	if !server {
		return
	}
	route.Get("/push", push.Show)
	route.Post("/push/subscriptions", push.Store)
	route.Delete("/push/subscriptions", push.Destroy)
}
