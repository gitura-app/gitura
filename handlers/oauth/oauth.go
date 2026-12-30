// Package oauth makes the server build the OAuth 2.1 authorization server for its MCP endpoint (MCP sign-in):
// metadata, dynamic client registration, the authorization-code flow with PKCE (S256), refresh-token rotation
// and revocation. Clients are public, tokens and codes are stored hashed, and a code is single-use.
package oauth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"go.laravel.com/date"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/models"
)

// Paths of the endpoints; MCPPath is the protected resource.
const (
	MCPPath              = "/mcp"
	ResourceMetadataPath = "/.well-known/oauth-protected-resource"
	ServerMetadataPath   = "/.well-known/oauth-authorization-server"
	AuthorizePath        = "/oauth/authorize"
	TokenPath            = "/oauth/token" // #nosec G101 -- a route path, not a credential.
	RegisterPath         = "/oauth/register"
	RevokePath           = "/oauth/revoke"
)

// The token exchange (RFC 8693) a desktop app makes to sign the bridge on its machine in, trading its own
// access token for an agent's sign-in.
const (
	TokenExchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange" // #nosec G101 -- a URN, not a credential.
	AccessTokenType    = "urn:ietf:params:oauth:token-type:access_token"   // #nosec G101 -- a URN, not a credential.
)

// PastedRedirectURI is the redirect URI of a sign-in from a terminal the browser can't reach, such as one over
// SSH: the consent page shows the code for the user to paste there. Any client may use it without registering it,
// so one that registered before it existed keeps its ID.
const PastedRedirectURI = "urn:ietf:wg:oauth:2.0:oob"

// Registration limits, so one request can't store much.
const (
	maxRedirectURIs = 10
	maxURILen       = 2000
	maxNameLen      = 100
)

// Issuer returns the authorization server's issuer: the application's URL without a trailing slash. ctx
// carries the Laravel application.
func Issuer(ctx context.Context) string {
	return strings.TrimSuffix(urls.To(ctx, "/"), "/")
}

// Resource returns the MCP endpoint's URL, the resource every token is for.
func Resource(ctx context.Context) string {
	return Issuer(ctx) + MCPPath
}

// ResourceMetadataURL returns where the MCP endpoint's protected-resource metadata lives (RFC 9728).
func ResourceMetadataURL(ctx context.Context) string {
	return Issuer(ctx) + ResourceMetadataPath + MCPPath
}

// ProtectedResource answers the MCP endpoint's protected-resource metadata.
func ProtectedResource(r *web.Request) *web.Response {
	return web.JSON(oauthex.ProtectedResourceMetadata{
		Resource:               Resource(r),
		AuthorizationServers:   []string{Issuer(r)},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "gitura",
	}).WithHeader("Access-Control-Allow-Origin", "*")
}

// serverMetadata is RFC 8414 authorization-server metadata.
type serverMetadata struct {
	Issuer                            string   `json:"issuer"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	RegistrationEndpoint              string   `json:"registration_endpoint"`
	RevocationEndpoint                string   `json:"revocation_endpoint"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
	RevocationEndpointAuthMethods     []string `json:"revocation_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
	// PastedCodeSupported is gitura's own: PastedRedirectURI works here.
	PastedCodeSupported bool `json:"gitura_pasted_code_supported"`
}

// AuthorizationServer answers the authorization-server metadata.
func AuthorizationServer(r *web.Request) *web.Response {
	base := Issuer(r)
	none := []string{"none"}
	return web.JSON(serverMetadata{
		Issuer:                            base,
		AuthorizationEndpoint:             base + AuthorizePath,
		TokenEndpoint:                     base + TokenPath,
		RegistrationEndpoint:              base + RegisterPath,
		RevocationEndpoint:                base + RevokePath,
		ResponseTypesSupported:            []string{"code"},
		GrantTypesSupported:               []string{"authorization_code", "refresh_token", TokenExchangeGrant},
		TokenEndpointAuthMethodsSupported: none,
		RevocationEndpointAuthMethods:     none,
		CodeChallengeMethodsSupported:     []string{"S256"},
		PastedCodeSupported:               true,
	}).WithHeader("Access-Control-Allow-Origin", "*")
}

// oauthError answers an RFC 6749 error.
func oauthError(status int, code, description string) *web.Response {
	return web.JSON(map[string]string{"error": code, "error_description": description}).
		WithStatus(status).
		WithHeader("Cache-Control", "no-store")
}

// Register stores a public client (RFC 7591). Its redirect URIs must be https, loopback http, or a native
// app's private-use scheme.
func Register(r *web.Request) *web.Response {
	in, err := r.JSON[oauthex.ClientRegistrationMetadata]()
	if err != nil {
		return oauthError(http.StatusBadRequest, "invalid_client_metadata", "the body must be a JSON client registration")
	}
	if code, description := checkRegistration(in); code != "" {
		return oauthError(http.StatusBadRequest, code, description)
	}
	name := strings.TrimSpace(in.ClientName)
	if name == "" {
		name = "Unnamed agent"
	}
	if len(name) > maxNameLen {
		name = name[:maxNameLen]
	}
	c, err := models.RegisterOAuthClient(r, name, in.RedirectURIs)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(&oauthex.ClientRegistrationResponse{
		ClientRegistrationMetadata: oauthex.ClientRegistrationMetadata{
			RedirectURIs:            in.RedirectURIs,
			ClientName:              name,
			TokenEndpointAuthMethod: "none",
			GrantTypes:              []string{"authorization_code", "refresh_token"},
			ResponseTypes:           []string{"code"},
		},
		ClientID:         c.ID,
		ClientIDIssuedAt: date.Now(r),
	}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

// checkRegistration returns the RFC 7591 error code and description for a registration gitura refuses.
func checkRegistration(in oauthex.ClientRegistrationMetadata) (code, description string) {
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > maxRedirectURIs {
		return "invalid_redirect_uri", "give 1 to 10 redirect_uris"
	}
	for _, u := range in.RedirectURIs {
		if !validRedirectURI(u) {
			return "invalid_redirect_uri", "redirect URI not allowed: " + u
		}
	}
	if slices.ContainsFunc(in.GrantTypes, func(g string) bool { return g != "authorization_code" && g != "refresh_token" }) {
		return "invalid_client_metadata", "only authorization_code and refresh_token grants are supported"
	}
	return "", ""
}

// validRedirectURI reports whether a client may register u: no fragment, and https, http on a loopback host,
// or a native app's private-use scheme (RFC 8252); never a scheme a browser runs or reads locally.
func validRedirectURI(u string) bool {
	p, err := url.Parse(u)
	if err != nil || len(u) > maxURILen || p.Fragment != "" || p.Scheme == "" {
		return false
	}
	switch strings.ToLower(p.Scheme) {
	case "https":
		return p.Host != ""
	case "http":
		return isLoopback(p.Hostname())
	case "javascript", "data", "file", "vbscript", "about", "blob", "ws", "wss", "ftp":
		return false
	}
	return true
}

// loopbackHTTP reports whether u is an http URI on a loopback host.
func loopbackHTTP(u string) bool {
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "http" && isLoopback(p.Hostname()) && p.Fragment == ""
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// redirectAllowed reports whether requested is one of registered, exactly; a loopback http URI may differ only
// in its port (RFC 8252 §7.3), since native apps listen on whatever port is free.
func redirectAllowed(registered []string, requested string) bool {
	if slices.Contains(registered, requested) {
		return true
	}
	q, err := url.Parse(requested)
	if err != nil || q.Scheme != "http" || !isLoopback(q.Hostname()) || q.Fragment != "" {
		return false
	}
	return slices.ContainsFunc(registered, func(reg string) bool {
		g, err := url.Parse(reg)
		return err == nil && g.Scheme == "http" && g.Hostname() == q.Hostname() && g.Path == q.Path && g.RawQuery == q.RawQuery
	})
}

// tokenRequest is a token or revocation request's form.
type tokenRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
	Resource     string `json:"resource"`
	Token        string `json:"token"`
	// SubjectToken and SubjectTokenType are a token exchange's: the desktop app's access token.
	SubjectToken     string `json:"subject_token"`
	SubjectTokenType string `json:"subject_token_type"`
}

// tokenResponse is RFC 6749 §5.1's successful token response.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	// IssuedTokenType is set for a token exchange (RFC 8693 §2.2.1).
	IssuedTokenType string `json:"issued_token_type,omitempty"`
}

// Errors of a token request that are the client's, not the grant's.
var (
	errUnsupportedGrant = errors.New("unsupported_grant_type")
	errBadExchange      = errors.New("invalid_request")
)

// grant returns the tokens in's grant gets.
func grant(r *web.Request, in tokenRequest) (models.IssuedTokens, error) {
	switch in.GrantType {
	case "authorization_code":
		return models.ExchangeOAuthCode(r, in.ClientID, in.Code, in.RedirectURI, in.CodeVerifier)
	case "refresh_token":
		return models.RefreshOAuthToken(r, in.ClientID, in.RefreshToken)
	case TokenExchangeGrant:
		if in.SubjectToken == "" || in.SubjectTokenType != AccessTokenType {
			return models.IssuedTokens{}, errBadExchange
		}
		return models.ExchangeAppToken(r, in.SubjectToken, in.ClientID)
	}
	return models.IssuedTokens{}, errUnsupportedGrant
}

// Token exchanges an authorization code, or rotates a refresh token, for new tokens.
func Token(r *web.Request) *web.Response {
	in, err := r.Bind[tokenRequest]()
	if err != nil || in.ClientID == "" {
		return oauthError(http.StatusBadRequest, "invalid_request", "send a form with grant_type and client_id")
	}
	if in.Resource != "" && in.Resource != Resource(r) {
		return oauthError(http.StatusBadRequest, "invalid_target", "the only resource is "+Resource(r))
	}
	issued, err := grant(r, in)
	if err != nil {
		return grantError(err)
	}
	res := tokenResponse{
		AccessToken: issued.Access, TokenType: "Bearer", ExpiresIn: int64(issued.ExpiresIn.Seconds()), RefreshToken: issued.Refresh,
	}
	if in.GrantType == TokenExchangeGrant {
		res.IssuedTokenType = AccessTokenType
	}
	return web.JSON(res).WithHeader("Cache-Control", "no-store")
}

// grantError answers a token request whose grant failed with err.
func grantError(err error) *web.Response {
	switch {
	case errors.Is(err, errUnsupportedGrant):
		return oauthError(http.StatusBadRequest, "unsupported_grant_type", "use authorization_code, refresh_token or "+TokenExchangeGrant)
	case errors.Is(err, errBadExchange):
		return oauthError(http.StatusBadRequest, "invalid_request", "a token exchange sends the desktop app's access token as subject_token, of subject_token_type "+AccessTokenType)
	case errors.Is(err, models.ErrInvalidGrant):
		return oauthError(http.StatusBadRequest, "invalid_grant", "the code, refresh token or subject token is invalid, expired, used or revoked")
	case errors.Is(err, models.ErrUnknownClient):
		return oauthError(http.StatusUnauthorized, "invalid_client", "unknown client_id; register again")
	}
	return web.Fail(err)
}

// Revoke ends the sign-in a client's access or refresh token belongs to (RFC 7009); unknown tokens succeed too.
func Revoke(r *web.Request) *web.Response {
	in, err := r.Bind[tokenRequest]()
	if err != nil || in.ClientID == "" || in.Token == "" {
		return oauthError(http.StatusBadRequest, "invalid_request", "send a form with token and client_id")
	}
	if err := models.RevokeOAuthToken(r, in.ClientID, in.Token); err != nil {
		return web.Fail(err)
	}
	return web.NoContent().WithStatus(http.StatusOK)
}
