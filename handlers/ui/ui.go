// Package ui holds what the frontend's JSON handlers share: the signed-in user's workspace, and errors
// answered with the status their prefix names.
package ui

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/internal/app"
	"app/internal/ghapi"
	"app/internal/review"
	"app/models"
	"app/services"
)

// Workspace returns the App serving the signed-in user.
func Workspace(r *web.Request) *app.App {
	return services.From(r).Workspaces.For(r.User[models.User]())
}

// Error is the body of a failed call. Message keeps the error's prefix, which the frontend matches on.
type Error struct {
	Message string `json:"message"`
}

// statuses maps an error's prefix to the status it answers with; any other error is a 500.
var statuses = map[string]int{
	"validation": http.StatusUnprocessableEntity,
	"notfound":   http.StatusNotFound,
	"conflict":   http.StatusConflict,
	"auth":       http.StatusUnauthorized,
	// Not 502: Cloudflare, in front of the public server, replaces a 502's body, and with it the message.
	"github": http.StatusFailedDependency,
}

// Fail answers err as an Error with the status its prefix names.
func Fail(err error) *web.Response {
	if errors.Is(err, review.ErrSignedOut) {
		// Whatever the call was doing prefixed it as its own failure.
		err = review.ErrSignedOut
	}
	status := http.StatusInternalServerError
	if prefix, _, ok := strings.Cut(err.Error(), ":"); ok {
		if s, known := statuses[prefix]; known {
			status = s
		}
	}
	return web.JSON(Error{Message: ghapi.Explain(err)}).WithStatus(status)
}

// Reply answers v as JSON, or err as Fail does.
func Reply(v any, err error) *web.Response {
	if err != nil {
		return Fail(err)
	}
	return web.JSON(v)
}

// Done answers 204, or err as Fail does.
func Done(err error) *web.Response {
	if err != nil {
		return Fail(err)
	}
	return web.NoContent()
}
