package app

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/grill"
	"app/internal/guide"
	"app/internal/inbox"
)

// AgentServer returns the MCP server a's user's agents reach at the server build's /mcp: a's stores, with
// the tool parameters that would read the server's files or run commands on it refused. It is a function, not
// a method, so Wails doesn't bind it.
func AgentServer(a *App) *mcp.Server {
	a.agentsOnce.Do(func() {
		a.agents = guide.NewMCPServer(a.guides, a.openGuide, grill.MCPTools(a.grills, a.openGrill), inbox.MCPTools(a.inbox))
		a.agents.AddReceivingMiddleware(refuseServerSide)
	})
	return a.agents
}

// serverRefused maps each tool parameter the server build refuses to why, and what to send instead.
var serverRefused = map[string]string{
	"reply_command": "validation: reply_command is not available on a gitura server, which never runs commands for you; loop on wait_for_inbox_events for the answer instead",
	"html_path":     "validation: html_path is not available on a gitura server, which can't read your files; send the page in html, or connect through `gitura mcp --server`, which sends the file for you",
	"tour_path":     "validation: tour_path is not available on a gitura server, which can't read your files; send the file's content in tour_json, or connect through `gitura mcp --server`, which sends the file for you",
}

// refuseServerSide answers a tool call that sets a parameter in serverRefused with a tool error.
func refuseServerSide(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := req.(*mcp.CallToolRequest)
		if !ok || call.Params == nil {
			return next(ctx, method, req)
		}
		var args map[string]json.RawMessage
		if json.Unmarshal(call.Params.Arguments, &args) != nil {
			return next(ctx, method, req)
		}
		for name, v := range args {
			if msg, refused := serverRefused[name]; refused && string(v) != "null" && string(v) != `""` {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}, nil
			}
		}
		return next(ctx, method, req)
	}
}
