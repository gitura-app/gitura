package app

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/go-github/v93/github"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"golang.org/x/oauth2"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/models"
)

// UseGitHubToken points a's GitHub clients at token, as a fresh sign-in does.
func UseGitHubToken(a *App, token social.Token) error {
	return a.useToken(token)
}

// useToken points the GitHub clients at tok. With the server build's OAuth credentials, a token that expires is
// refreshed shortly before it does, and each new one saved to the user's row.
func (a *App) useToken(tok social.Token) error {
	a.storedMu.Lock()
	defer a.storedMu.Unlock()
	_, err := a.signIn(tok, nil)
	return err
}

// signIn makes tok the sign-in; login is whose it is, nil when not known.
func (a *App) signIn(tok social.Token, login *string) (*account, error) {
	ts := tokenSource(a.ctx, refreshConfig(a.ctx), a.user, tok)
	client, err := ghapi.NewClientFrom(ts, tok.Access)
	if err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}
	acc := &account{client: client, tokens: ts, scope: tok.Access}
	if a.last != nil && a.last.scope == tok.Access {
		// adopt compares it once the token is refused, when GitHub no longer says whose it was.
		login = a.last.login.Load()
	}
	acc.login.Store(login)
	a.account.Store(acc)
	a.last = acc
	return acc, nil
}

// restore returns the sign-in, made from the user's stored token when there is none yet; nil when there is no token.
func (a *App) restore() (*account, error) {
	if acc := a.account.Load(); acc != nil {
		return acc, nil
	}
	a.storedMu.Lock()
	defer a.storedMu.Unlock()
	if acc := a.account.Load(); acc != nil {
		return acc, nil
	}
	tok, err := models.GitHubToken(a.ctx, a.user)
	if err != nil {
		return nil, fmt.Errorf("auth: read the GitHub token: %w", err)
	}
	if tok == nil {
		return nil, nil
	}
	return a.adopt(*tok)
}

// FollowStoredSignIn has a use the sign-in the desktop app stored last, for `gitura embed`, which runs beside it.
//
// Error prefixes: "auth:", "github:" — it couldn't be read, or GitHub couldn't say whose it is.
func FollowStoredSignIn(a *App) error { return a.followStored() }

// followStored moves to the sign-in stored now, which another process may have changed: a sign-out there clears it
// here, and another account's drops the unsent reviews.
func (a *App) followStored() error {
	a.storedMu.Lock()
	defer a.storedMu.Unlock()
	tok, err := models.GitHubToken(a.ctx, a.user)
	if err != nil {
		return fmt.Errorf("auth: read the GitHub token: %w", err)
	}
	acc := a.account.Load()
	switch {
	case tok == nil && acc != nil:
		a.clearToken()
		a.forgetReviews()
		return nil
	case tok == nil || (acc != nil && acc.scope == tok.Access):
		return nil
	}
	if _, err = a.adopt(*tok); err != nil {
		// Or it would go on as the account that was left.
		a.clearToken()
	}
	return err
}

// adopt signs in with tok, the user's stored token. When it replaces another, it first drops the unsent reviews and
// watches unless both are the same account's: the next one must not see or send them. Callers hold storedMu.
//
// Error prefix: "github:" — GitHub couldn't say whose tok is, so nothing changed.
func (a *App) adopt(tok social.Token) (*account, error) {
	last := a.last
	// A server user's row, unlike the desktop's, only ever holds tokens of one GitHub account.
	if last == nil || last.scope == tok.Access || refreshConfig(a.ctx) != nil {
		return a.signIn(tok, nil)
	}
	login, err := a.loginOf(tok)
	if err != nil {
		return nil, err
	}
	if before := last.login.Load(); before == nil || !strings.EqualFold(*before, login) {
		a.clearToken()
		a.forgetReviews()
	}
	return a.signIn(tok, &login)
}

func (a *App) loginOf(tok social.Token) (string, error) {
	client, err := ghapi.NewClientFrom(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: tok.Access}), tok.Access)
	if err != nil {
		return "", fmt.Errorf("github: %w", err)
	}
	u, _, err := client.Users.Get(a.ctx, "")
	if err != nil {
		return "", fmt.Errorf("github: get authenticated user: %w", err)
	}
	return u.GetLogin(), nil
}

// forgetReviews drops every pull request's unsent review and watch, for the next account to sign in.
func (a *App) forgetReviews() {
	a.Reviews().Forget()
	a.watch().Forget()
}

// clearToken forgets the GitHub clients, but not the stored token.
func (a *App) clearToken() {
	a.account.Store(nil)
}

// account is a GitHub sign-in. It is swapped whole, so a call under way keeps the client it started with.
type account struct {
	client *github.Client
	// tokens is client's token source, and scope keeps its cached responses apart.
	tokens oauth2.TokenSource
	scope  string
	// login is the user's login, nil until viewerLogin or GetAuthState reads it.
	login atomic.Pointer[string]
}

// github returns the authenticated GitHub client, nil until signed in.
func (a *App) github() *github.Client {
	if acc := a.account.Load(); acc != nil {
		return acc.client
	}
	return nil
}

// gitHubHTTP returns a client for GitHub's GraphQL and raw REST calls, authenticated as github's is.
func (a *App) gitHubHTTP() *http.Client {
	if acc := a.account.Load(); acc != nil && acc.tokens != nil {
		return ghapi.NewHTTPClientFrom(acc.tokens, acc.scope)
	}
	return ghapi.NewHTTPClientFrom(oauth2.StaticTokenSource(&oauth2.Token{}), "")
}

// viewerLogin returns the authenticated user's login, fetched once per sign-in.
func (a *App) viewerLogin() (string, error) {
	acc := a.account.Load()
	if acc == nil {
		return "", fmt.Errorf("auth: not authenticated")
	}
	if login := acc.login.Load(); login != nil {
		return *login, nil
	}
	u, _, err := acc.client.Users.Get(a.ctx, "")
	if err != nil {
		return "", fmt.Errorf("github: get authenticated user: %w", err)
	}
	acc.login.Store(u.Login)
	return u.GetLogin(), nil
}

// knownLogin is the authenticated user's login when it was read before, else "".
func (a *App) knownLogin() string {
	if acc := a.account.Load(); acc != nil {
		if login := acc.login.Load(); login != nil {
			return *login
		}
	}
	return ""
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
