package routes

import (
	"go.laravel.com/routing"

	"app/handlers/account"
)

// Account registers deleting the user's account, which only the server build has.
func Account(route *routing.Router, server bool) {
	if server {
		route.Delete("/account", account.Destroy)
	}
}
