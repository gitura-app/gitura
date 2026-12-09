// Package me answers who the signed-in user is.
package me

import (
	"go.laravel.com/web"

	"app/models"
)

// Show returns the signed-in user.
func Show(r *web.Request) *web.Response {
	return web.JSON(r.User[models.User]())
}
