package ui

import (
	"go.laravel.com/web"

	"app/internal/app"
)

// FollowServer is the desktop's middleware on the routes of what agents ask the user: while the app follows a
// gitura server, it forwards them to that server's /api routes instead of answering from this machine's
// database.
type FollowServer struct{}

// Handle forwards r to the followed server, or hands it on when the app follows none.
func (FollowServer) Handle(r *web.Request, next web.Next) *web.Response {
	if h := app.ServerForward(Workspace(r)); h != nil {
		return web.WrapHandler(h)(r)
	}
	return next(r)
}
