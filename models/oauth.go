package models

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Lifetimes of what MCP sign-in issues. A refresh token's lifetime restarts at every refresh.
const (
	OAuthCodeTTL    = 2 * time.Minute
	OAuthAccessTTL  = time.Hour
	OAuthRefreshTTL = 30 * 24 * time.Hour
)

// Scopes a sign-in is granted, stored separated by spaces. An agent's sign-in (ScopeMCP) reaches only /mcp; the
// desktop app's (ScopeApp) reaches only /api, where the user answers what agents post, so an agent can't answer its
// own questions. ScopePRs adds reading the user's pull requests to an agent's, and lets the app hand that on to the
// agents on its computer; sign-ins from before the consent page mentioned it don't have it.
const (
	ScopeMCP = "mcp"
	ScopeApp = "app"
	ScopePRs = "pull_requests"
)

// HasScope reports whether granted, a sign-in's stored scopes, includes scope.
func HasScope(granted, scope string) bool {
	return slices.Contains(strings.Fields(granted), scope)
}

// ErrInvalidGrant is a code or refresh token that is unknown, expired, used, revoked or not the client's, or
// a code whose redirect URI or PKCE verifier doesn't match.
var ErrInvalidGrant = errors.New("invalid_grant")

// ErrUnknownClient is a token exchange for a client the server doesn't know.
var ErrUnknownClient = errors.New("invalid_client")

// OAuthClient is an MCP client registered through dynamic client registration. Clients are public: they hold
// no secret, and PKCE protects their codes.
type OAuthClient struct {
	ID           string            `json:"client_id" db:",uuid"`
	Name         string            `json:"client_name"`
	RedirectURIs db.JSON[[]string] `json:"redirect_uris" db:"redirect_uris"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// TableName names OAuthClient's table; the convention would split "OAuth".
func (OAuthClient) TableName() string { return "oauth_clients" }

// OAuthCode is an authorization code a user granted a client. Only its hash is stored.
type OAuthCode struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	ClientID    string     `json:"client_id"`
	CodeHash    string     `json:"-"`
	RedirectURI string     `json:"redirect_uri"`
	Challenge   string     `json:"-"`
	Scope       string     `json:"scope"`
	ExpiresAt   time.Time  `json:"expires_at"`
	UsedAt      *time.Time `json:"used_at"`
	// TokenID is the sign-in the code was exchanged for, revoked if the code is presented again.
	TokenID   *int64    `json:"token_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName names OAuthCode's table.
func (OAuthCode) TableName() string { return "oauth_codes" }

// OAuthToken is one MCP sign-in: a user's grant to a client, with the hashes of its current access and
// refresh tokens. Revoking a sign-in deletes it.
type OAuthToken struct {
	ID               int64      `json:"id"`
	UserID           int64      `json:"user_id"`
	ClientID         string     `json:"client_id"`
	Scope            string     `json:"scope"`
	AccessHash       string     `json:"-"`
	AccessExpiresAt  time.Time  `json:"access_expires_at"`
	RefreshHash      string     `json:"-"`
	RefreshExpiresAt time.Time  `json:"refresh_expires_at"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// TableName names OAuthToken's table.
func (OAuthToken) TableName() string { return "oauth_tokens" }

// IssuedTokens are the tokens a client gets, in the clear; only their hashes are stored.
type IssuedTokens struct {
	Access  string
	Refresh string
	// ExpiresIn is the access token's lifetime.
	ExpiresIn time.Duration
}

// hashSecret returns the SHA-256 of a token or code, the form it is stored and looked up in.
func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// newSecret returns a random token with a prefix that names its kind, for secret scanners.
func newSecret(prefix string) string {
	return prefix + rand.Text()
}

// RegisterOAuthClient stores a client with its name and redirect URIs, which the caller has validated.
func RegisterOAuthClient(ctx context.Context, name string, redirectURIs []string) (OAuthClient, error) {
	c := OAuthClient{Name: name, RedirectURIs: db.NewJSON(redirectURIs)}
	err := model.Create(ctx, &c)
	return c, err
}

// FindOAuthClient returns the client with id; a db not-found error when there is none.
func FindOAuthClient(ctx context.Context, id string) (OAuthClient, error) {
	return model.Find[OAuthClient](ctx, id)
}

// IssueOAuthCode stores a code user granted client for redirectURI and PKCE challenge (S256), with scope, the
// scopes granted separated by spaces, and returns it.
func IssueOAuthCode(ctx context.Context, user int64, client, redirectURI, challenge, scope string) (string, error) {
	code := newSecret("gitura_ac_")
	err := model.Create(ctx, &OAuthCode{
		UserID: user, ClientID: client, CodeHash: hashSecret(code), RedirectURI: redirectURI, Challenge: challenge, Scope: scope,
		ExpiresAt: date.Now(ctx).Add(OAuthCodeTTL),
	})
	return code, err
}

// ExchangeOAuthCode trades code for a new sign-in's tokens. The code is spent on its first presentation, valid
// or not; presenting it again revokes the sign-in it was exchanged for.
func ExchangeOAuthCode(ctx context.Context, client, code, redirectURI, verifier string) (IssuedTokens, error) {
	c, err := model.Query[OAuthCode]().WhereEq("code_hash", hashSecret(code)).First(ctx)
	if db.IsNotFound(err) {
		return IssuedTokens{}, ErrInvalidGrant
	}
	if err != nil {
		return IssuedTokens{}, err
	}
	now := date.Now(ctx)
	if err := spend(ctx, c, now); err != nil {
		return IssuedTokens{}, err
	}
	if c.ClientID != client || c.RedirectURI != redirectURI || !now.Before(c.ExpiresAt) || !pkceMatches(c.Challenge, verifier) {
		return IssuedTokens{}, ErrInvalidGrant
	}
	issued, t := newTokens(ctx)
	t.UserID, t.ClientID, t.Scope = c.UserID, client, c.Scope
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &t); err != nil {
			return err
		}
		_, err := model.Query[OAuthCode]().WhereEq("id", c.ID).Update(ctx, db.Values{"token_id": t.ID})
		return err
	})
	return issued, err
}

// spend marks c used. A code used before is a replay: the sign-in it was exchanged for is revoked.
func spend(ctx context.Context, c OAuthCode, now time.Time) error {
	spent, err := model.Query[OAuthCode]().WhereEq("id", c.ID).WhereNull("used_at").Update(ctx, db.Values{"used_at": now})
	if err != nil || spent == 1 {
		return err
	}
	if c.TokenID != nil {
		if _, err := model.Query[OAuthToken]().WhereEq("id", *c.TokenID).Delete(ctx); err != nil {
			return err
		}
	}
	return ErrInvalidGrant
}

// pkceMatches reports whether verifier is the S256 preimage of challenge.
func pkceMatches(challenge, verifier string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

// newTokens returns fresh tokens in the clear and a sign-in row holding their hashes and expiries.
func newTokens(ctx context.Context) (IssuedTokens, OAuthToken) {
	now := date.Now(ctx)
	issued := IssuedTokens{Access: newSecret("gitura_at_"), Refresh: newSecret("gitura_rt_"), ExpiresIn: OAuthAccessTTL}
	return issued, OAuthToken{
		AccessHash: hashSecret(issued.Access), AccessExpiresAt: now.Add(OAuthAccessTTL),
		RefreshHash: hashSecret(issued.Refresh), RefreshExpiresAt: now.Add(OAuthRefreshTTL),
	}
}

// RefreshOAuthToken rotates a sign-in's tokens: refresh, the client's current refresh token, stops working.
func RefreshOAuthToken(ctx context.Context, client, refresh string) (IssuedTokens, error) {
	issued, t := newTokens(ctx)
	rotated, err := model.Query[OAuthToken]().
		WhereEq("refresh_hash", hashSecret(refresh)).
		WhereEq("client_id", client).
		Where("refresh_expires_at", ">", date.Now(ctx)).
		Update(ctx, db.Values{
			"access_hash": t.AccessHash, "access_expires_at": t.AccessExpiresAt,
			"refresh_hash": t.RefreshHash, "refresh_expires_at": t.RefreshExpiresAt,
		})
	if err != nil {
		return IssuedTokens{}, err
	}
	if rotated == 0 {
		return IssuedTokens{}, ErrInvalidGrant
	}
	return issued, nil
}

// ExchangeAppToken trades a desktop app's access token (ScopeApp) for a new agent sign-in (ScopeMCP) of the
// same user for client, so the bridge on the app's machine starts signed in without a second consent. An agent's
// token can't be traded the other way, or at all.
func ExchangeAppToken(ctx context.Context, appAccess, client string) (IssuedTokens, error) {
	app, ok, err := OAuthAccess(ctx, appAccess)
	if err != nil {
		return IssuedTokens{}, err
	}
	if !ok || !HasScope(app.Scope, ScopeApp) {
		return IssuedTokens{}, ErrInvalidGrant
	}
	if _, err := FindOAuthClient(ctx, client); db.IsNotFound(err) {
		return IssuedTokens{}, ErrUnknownClient
	} else if err != nil {
		return IssuedTokens{}, err
	}
	issued, t := newTokens(ctx)
	t.UserID, t.ClientID, t.Scope = app.UserID, client, ScopeMCP
	if HasScope(app.Scope, ScopePRs) {
		t.Scope += " " + ScopePRs
	}
	return issued, model.Create(ctx, &t)
}

// RevokeOAuthToken ends the sign-in that token, an access or refresh token of client, belongs to. An unknown
// token is not an error (RFC 7009).
func RevokeOAuthToken(ctx context.Context, client, token string) error {
	h := hashSecret(token)
	_, err := model.Query[OAuthToken]().
		WhereEq("client_id", client).
		WhereGroup(func(q *model.Builder[OAuthToken]) *model.Builder[OAuthToken] {
			return q.WhereEq("access_hash", h).OrWhere("refresh_hash", "=", h)
		}).
		Delete(ctx)
	return err
}

// lastUsedStep is how stale last_used_at may get before a request writes it again.
const lastUsedStep = time.Minute

// OAuthAccess returns the sign-in whose unexpired access token this is: its user, client and expiry; ok is
// false for any token that isn't one.
func OAuthAccess(ctx context.Context, access string) (t OAuthToken, ok bool, err error) {
	t, err = model.Query[OAuthToken]().WhereEq("access_hash", hashSecret(access)).First(ctx)
	if db.IsNotFound(err) {
		return OAuthToken{}, false, nil
	}
	if err != nil {
		return OAuthToken{}, false, err
	}
	now := date.Now(ctx)
	if !now.Before(t.AccessExpiresAt) {
		return OAuthToken{}, false, nil
	}
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) > lastUsedStep {
		if _, err := model.Query[OAuthToken]().WhereEq("id", t.ID).Update(ctx, db.Values{"last_used_at": now}); err != nil {
			return OAuthToken{}, false, err
		}
	}
	return t, true, nil
}

// MCPSignIns returns user's sign-ins with their clients' names, newest first.
func MCPSignIns(ctx context.Context, user int64) ([]OAuthToken, map[string]string, error) {
	tokens, err := model.Query[OAuthToken]().WhereEq("user_id", user).OrderByDesc("id").Get(ctx)
	if err != nil || len(tokens) == 0 {
		return tokens, nil, err
	}
	ids := make([]string, len(tokens))
	for i, t := range tokens {
		ids[i] = t.ClientID
	}
	clients, err := model.Query[OAuthClient]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	names := make(map[string]string, len(clients))
	for _, c := range clients {
		names[c.ID] = c.Name
	}
	return tokens, names, nil
}

// RevokeMCPSignIn deletes user's sign-in id and reports whether there was one.
func RevokeMCPSignIn(ctx context.Context, user, id int64) (bool, error) {
	n, err := model.Query[OAuthToken]().WhereEq("user_id", user).WhereEq("id", id).Delete(ctx)
	return n > 0, err
}
