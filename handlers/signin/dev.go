//go:build dev

package signin

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	imodel "app/internal/model"
	"app/models"
)

// devGitHubID keys the dev user; GitHub's IDs start at 1, so no real account shares it.
const devGitHubID = 0

// DevLogin signs the browser in as a local test user, admitted past the waitlist and without a GitHub token, and
// opens the app.
func DevLogin(r *web.Request) *web.Response {
	user, _, err := model.UpdateOrCreate[models.User](r, db.Values{"github_id": devGitHubID},
		db.Values{"login": "dev", "name": "Dev User", "waitlisted_at": nil, "last_seen_at": date.Now(r)})
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/")
}

// DevState answers State, except that the dev user, who has no GitHub token, counts as signed in so the app opens.
func DevState(r *web.Request) *web.Response {
	if u := r.User[models.User](); u != nil && u.GitHubID != nil && *u.GitHubID == devGitHubID {
		return web.JSON(imodel.AuthState{IsAuthenticated: true, Login: u.Login})
	}
	return State(r)
}
