package oauth

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// AppUser is the request guard of the server build's /api routes: the user whose desktop app's access token
// (ScopeApp) the request carries, or nil for any other token, an agent's included.
func AppUser(r *web.Request) (*models.User, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}
	t, ok, err := models.OAuthAccess(r, token)
	if err != nil || !ok || !models.HasScope(t.Scope, models.ScopeApp) {
		return nil, err
	}
	user, err := model.Find[models.User](r, t.UserID)
	return auth.Found(&user, err)
}
