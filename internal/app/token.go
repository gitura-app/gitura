package app

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"golang.org/x/oauth2"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/models"
)

// UseGitHubToken points a's GitHub clients at token, as a fresh sign-in does; it is a function, not a method, so
// Wails doesn't bind it.
func UseGitHubToken(a *App, token social.Token) error {
	return a.useToken(token)
}

// useToken points the GitHub clients at tok. With the server build's OAuth credentials, a token that expires (as a
// GitHub App's does) is refreshed shortly before it does, and each new one saved to the user's row.
func (a *App) useToken(tok social.Token) error {
	ts := tokenSource(a.ctx, refreshConfig(a.ctx), a.user, tok)
	client, err := ghapi.NewClientFrom(ts, tok.Access)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	a.tokens, a.tokenScope, a.ghClient, a.login = ts, tok.Access, client, ""
	return nil
}

// clearToken forgets the GitHub clients, but not the stored token.
func (a *App) clearToken() {
	a.tokens, a.tokenScope, a.ghClient, a.login = nil, "", nil, ""
}

// gitHubHTTP returns a client for GitHub's GraphQL and raw REST calls, authenticated as ghClient is.
func (a *App) gitHubHTTP() *http.Client {
	ts := a.tokens
	if ts == nil {
		ts = oauth2.StaticTokenSource(&oauth2.Token{})
	}
	return ghapi.NewHTTPClientFrom(ts, a.tokenScope)
}

// refreshConfig returns the OAuth credentials and token endpoint users sign in with, or nil when the application has
// none, as on the desktop, whose device-flow tokens never expire.
func refreshConfig(ctx context.Context) *oauth2.Config {
	s := config.From(ctx).Social
	if s.GitHub == nil {
		return nil
	}
	return &oauth2.Config{
		ClientID:     s.GitHub.ClientID,
		ClientSecret: s.GitHub.ClientSecret,
		Endpoint: oauth2.Endpoint{
			TokenURL:  cmp.Or(s.GitHubURL, "https://github.com") + "/login/oauth/access_token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}
}

// refreshEarly is how long before a token expires it is refreshed, so a call never starts with one that dies
// on the way.
const refreshEarly = time.Minute

// tokenSource returns tok as a token source; with conf, a token that expires is refreshed through conf and
// each new one saved to user's row.
func tokenSource(ctx context.Context, conf *oauth2.Config, user int64, tok social.Token) oauth2.TokenSource {
	t := &oauth2.Token{AccessToken: tok.Access, RefreshToken: tok.Refresh, Expiry: tok.ExpiresAt}
	if conf == nil || tok.Refresh == "" {
		return oauth2.StaticTokenSource(t)
	}
	return &savedTokens{
		ctx:    ctx,
		user:   user,
		scopes: tok.Scopes,
		saved:  tok.Access,
		src:    oauth2.ReuseTokenSourceWithExpiry(t, conf.TokenSource(ctx, t), refreshEarly),
	}
}

// savedTokens saves each token src refreshes to the user's row: GitHub rotates the refresh token on every
// refresh, so the one stored must always be the latest.
type savedTokens struct {
	ctx    context.Context
	user   int64
	scopes []string
	src    oauth2.TokenSource

	mu sync.Mutex
	// saved is the access token the user's row holds.
	saved string
}

// Token returns a valid token, refreshing and saving it when it is about to expire.
func (s *savedTokens) Token() (*oauth2.Token, error) {
	t, err := s.src.Token()
	if err != nil {
		return nil, fmt.Errorf("auth: refresh the GitHub token: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.AccessToken == s.saved {
		return t, nil
	}
	tok := social.Token{Access: t.AccessToken, Refresh: t.RefreshToken, ExpiresAt: t.Expiry, Scopes: s.scopes}
	if err := models.SaveGitHubToken(s.ctx, s.user, &tok); err != nil {
		// The old refresh token is spent, so keep this call going and try the save again on the next one.
		logger.L.Warn("auth: save the refreshed GitHub token", "user", s.user, "err", err)
		return t, nil
	}
	s.saved = t.AccessToken
	return t, nil
}
