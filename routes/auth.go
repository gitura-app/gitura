package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/routing"

	"app/handlers/account"
	"app/handlers/signin"
)

// authState answers whether the user is signed in to GitHub; a `dev`-tagged build swaps it.
var authState = signin.State

// Auth registers GitHub sign-in, which only the server build configures, and the auth state and sign-out
// both builds' frontends call; a guest's state is "signed out", not a 401.
func Auth(route *routing.Router) {
	route.Middleware(account.ThrottleSignIn{}).Group(func(route *routing.Router) {
		route.Get("/auth/github/redirect", signin.Redirect)
		route.Get("/auth/github/callback", signin.Callback)
	})
	route.Get(UIPrefix+"/auth/state", authState)
	route.Middleware(auth.Authenticate{}).Post(UIPrefix+"/auth/logout", signin.Logout)
}
