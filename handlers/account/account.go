// Package account guards the server build's open sign-up: rate limits, when each user last used the app, and
// deleting an account.
package account

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/logger"
	"app/models"
	"app/services"
)

// Throttle limits each user's /ui requests to Guards.PerMinute, and those that write or call GitHub to
// Guards.StrictPerMinute as well. The desktop has no limits.
type Throttle struct{}

// Handle counts r against the user's limits.
func (Throttle) Handle(r *web.Request, next web.Next) *web.Response {
	g := services.From(r).Guards
	if strict(r) && g.StrictPerMinute > 0 {
		handler := next
		next = func(r *web.Request) *web.Response {
			return middleware.ThrottlePerMinute(g.StrictPerMinute).WithBucket("ui-strict").Handle(r, handler)
		}
	}
	if g.PerMinute > 0 {
		return middleware.ThrottlePerMinute(g.PerMinute).WithBucket("ui").Handle(r, next)
	}
	return next(r)
}

// strict reports whether r writes or reads pull requests from GitHub.
func strict(r *web.Request) bool {
	return r.Method != http.MethodGet || r.URL.Path == "/ui/prs" || strings.HasPrefix(r.URL.Path, "/ui/prs/")
}

// ThrottleSignIn limits the requests of each IPv4 address or IPv6 /64 network to the GitHub and MCP sign-in routes to
// Guards.SignInPerMinute.
type ThrottleSignIn struct{}

// Handle counts r against its address's or network's limit.
func (ThrottleSignIn) Handle(r *web.Request, next web.Next) *web.Response {
	n := services.From(r).Guards.SignInPerMinute
	if n <= 0 {
		return next(r)
	}
	return middleware.ThrottlePerMinute(n).WithBucket("signin").WithKey("ip:"+r.IPNetwork()).Handle(r, next)
}

// SeenAt records when each GitHub user last used the app, which idle account deletion goes by.
type SeenAt struct{}

// Handle updates the user's last_seen_at, at most once an hour.
func (SeenAt) Handle(r *web.Request, next web.Next) *web.Response {
	if u := r.User[models.User](); u != nil && !u.Local {
		if err := models.TouchLastSeen(r, u); err != nil {
			return web.Fail(err)
		}
	}
	return next(r)
}

// Destroy deletes the signed-in user's account and every row they own, after revoking their GitHub token, and
// signs them out.
func Destroy(r *web.Request) *web.Response {
	user := r.User[models.User]()
	token, err := models.GitHubToken(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if token != nil {
		// The user asked for their data to go; a token GitHub keeps is theirs to revoke in their GitHub settings.
		if err := revokeToken(r, token.Access); err != nil {
			logger.L.Warn("account: revoke the GitHub token", "user", user.ID, "err", err)
		}
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	if err := models.DeleteUser(r, user.ID); err != nil {
		return web.Fail(err)
	}
	services.From(r).Workspaces.Forget(user.ID)
	return ui.Done(nil)
}

// revokeToken revokes access, and only it: the desktop app can share the server's OAuth app, and revoking the
// whole grant would sign the user out there too.
func revokeToken(ctx context.Context, access string) error {
	social := config.From(ctx).Social
	if social.GitHub == nil {
		return nil
	}
	// GitHub Enterprise Server serves its API under /api/v3, as Laravel's GitHub sign-in assumes.
	api := "https://api.github.com"
	if social.GitHubURL != "" {
		api = social.GitHubURL + "/api/v3"
	}
	body, err := json.Marshal(map[string]string{"access_token": access})
	if err != nil {
		return err
	}
	endpoint := api + "/applications/" + url.PathEscape(social.GitHub.ClientID) + "/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(social.GitHub.ClientID, social.GitHub.ClientSecret)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	// 404: GitHub has no such token, as when the user already revoked it there.
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusNotFound {
		return fmt.Errorf("github: revoke the token: %s", res.Status)
	}
	return nil
}
