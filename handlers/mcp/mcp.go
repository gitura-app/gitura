// Package mcp serves the signed-in user's agent tools at the server build's /mcp, over streamable HTTP, to
// bearer tokens from MCP sign-in.
package mcp

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/model"

	"app/handlers/oauth"
	"app/internal/app"
	"app/internal/logger"
	"app/models"
	"app/services"
)

// Handler answers MCP requests for the user whose access token they carry. A request without a valid token
// gets a 401 whose WWW-Authenticate header points at the protected-resource metadata, where an MCP client
// starts sign-in.
func Handler() http.Handler {
	// Stateless: every request stands alone, so no session outlives a revoked token or a restart.
	// Localhost protection would refuse a proxy on the same host (such as a tunnel); TrustHosts covers rebinding.
	return requireToken(mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true, DisableLocalhostProtection: true}))
}

// requireToken serves next to requests with a valid access token, and answers others 401.
func requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		opts := &auth.RequireBearerTokenOptions{ResourceMetadataURL: oauth.ResourceMetadataURL(req.Context())}
		auth.RequireBearerToken(verify, opts)(next).ServeHTTP(w, req)
	})
}

// verify resolves an access token to its user, with its client under app.ClientIDKey, and under app.ReadsPRsKey
// whether it may read the user's pull requests.
func verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	t, ok, err := models.OAuthAccess(ctx, token)
	if err != nil {
		return nil, err
	}
	if !ok || !models.HasScope(t.Scope, models.ScopeMCP) {
		return nil, fmt.Errorf("%w: unknown, expired or revoked token", auth.ErrInvalidToken)
	}
	return &auth.TokenInfo{UserID: strconv.FormatInt(t.UserID, 10), Expiration: t.AccessExpiresAt, Extra: map[string]any{
		app.ClientIDKey: t.ClientID, app.ReadsPRsKey: models.HasScope(t.Scope, models.ScopePRs),
	}}, nil
}

// workspace returns the App of the user verify found; nil if the user is gone.
func workspace(req *http.Request) *app.App {
	ctx := req.Context()
	id, err := strconv.ParseInt(auth.TokenInfoFromContext(ctx).UserID, 10, 64)
	if err != nil {
		return nil
	}
	user, err := model.Find[models.User](ctx, id)
	if err != nil {
		logger.L.Warn("mcp: load the token's user", "user", id, "err", err)
		return nil
	}
	return services.From(ctx).Workspaces.For(&user)
}

// server returns the MCP server of the user verify found; nil (a 400) if the user is gone.
func server(req *http.Request) *mcp.Server {
	a := workspace(req)
	if a == nil {
		return nil
	}
	g := services.From(req.Context()).Guards
	return app.AgentServer(a, app.AgentLimits{MaxWaitSeconds: g.MaxWaitSeconds, PRCallsPerMinute: g.StrictPerMinute})
}
