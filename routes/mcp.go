package routes

import (
	"io/fs"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/mcp"
	"app/handlers/oauth"
)

// MCP registers the server build's MCP endpoint and the MCP sign-in endpoints agents call, which carry no
// session or CSRF token; the desktop (spa is nil) serves agents on its socket instead.
func MCP(spa fs.FS) func(*routing.Router, *config.Config) {
	return func(route *routing.Router, _ *config.Config) {
		if spa == nil {
			return
		}
		// Outlasts the longest wait_for_*events (300 s). JSON escapes each < > & in a 4 MiB visual as 6 bytes.
		route.Handle(oauth.MCPPath, mcp.Handler()).Timeout(6 * time.Minute).Limits(web.Limits{Body: 32 << 20})
		route.Handle(mcp.RepliesPath, mcp.Replies()).Timeout(6 * time.Minute).Limits(web.Limits{Body: 1 << 20})
		route.Handle(mcp.RepliesStartPath, mcp.Replies()).Limits(web.Limits{Body: 4 << 10})
		route.Get(oauth.ResourceMetadataPath, oauth.ProtectedResource)
		route.Get(oauth.ResourceMetadataPath+oauth.MCPPath, oauth.ProtectedResource)
		route.Get(oauth.ServerMetadataPath, oauth.AuthorizationServer)
		route.Middleware(account.ThrottleSignIn{}).Group(func(route *routing.Router) {
			route.Post(oauth.RegisterPath, oauth.Register)
			route.Post(oauth.TokenPath, oauth.Token)
			route.Post(oauth.RevokePath, oauth.Revoke)
		})
	}
}

// mcpConsent registers the consent page an agent's sign-in opens in the browser; it needs the user's session.
func mcpConsent(route *routing.Router) {
	route.Get(oauth.AuthorizePath, oauth.Authorize)
	route.Post(oauth.AuthorizePath, oauth.Approve)
}

// mcpSignIns registers Settings' list of the agents the user signed in to MCP, under the /ui group.
func mcpSignIns(route *routing.Router) {
	route.Get("/mcp/sign-ins", oauth.SignIns)
	route.Delete("/mcp/sign-ins/{signin}", oauth.RevokeSignIn)
}
