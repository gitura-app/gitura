// Package signin signs users in to the server build with GitHub's OAuth web flow, and answers whether the user is signed
// in to GitHub.
package signin

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/app"
	ghauth "app/internal/auth"
	"app/internal/model"
	"app/models"
	"app/services"
)

// Redirect sends the user to GitHub to sign in.
func Redirect(r *web.Request) *web.Response {
	return social.RedirectWith(r, social.GitHub, social.Options{Scopes: []string{ghauth.Scope}})
}

// WaitlistURL is the page that tells a GitHub user they're on the waitlist; keep in step with AuthPage.vue.
const WaitlistURL = "/?waitlisted"

// Callback signs in the user GitHub sent back, creating their account on first sign-in, and opens the app; a
// user on the waitlist is told so instead.
func Callback(r *web.Request) *web.Response {
	profile, err := social.User(r, social.GitHub)
	if errors.Is(err, social.ErrDenied) {
		return web.Redirect("/")
	}
	if err != nil {
		return web.Fail(err)
	}
	user, err := models.SignInGitHub(r, profile, services.From(r).Guards.MaxUsers)
	if err != nil {
		return web.Fail(err)
	}
	if user.Waitlisted() {
		return web.Redirect(WaitlistURL)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}
	if err := app.UseGitHubToken(services.From(r).Workspaces.For(user), profile.Token); err != nil {
		return web.Fail(err)
	}
	// An agent's MCP sign-in sent a guest here; it continues on its consent page.
	return auth.RedirectIntended("/")
}

// State answers whether the user is signed in to GitHub; a guest is not.
func State(r *web.Request) *web.Response {
	if r.User[models.User]() == nil {
		return web.JSON(model.AuthState{})
	}
	return ui.Reply(ui.Workspace(r).GetAuthState())
}

// Logout signs the user out. The server build ends this browser's session only and keeps the GitHub token, which the
// user's agents still use; the desktop forgets the token.
func Logout(r *web.Request) *web.Response {
	if r.User[models.User]().Local {
		return ui.Done(ui.Workspace(r).Logout())
	}
	return ui.Done(auth.LogoutCurrentDevice(r))
}
