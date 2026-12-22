package app

import (
	"context"
	"io"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"

	"app/internal/logger"
	"app/internal/prtools"
)

// ServeLocalMCP serves the agents' MCP server on in and out straight over the state database, for when no app
// is listening on the socket: posting to the inbox then never starts the app, while starting a guided review
// or design grill launches it showing that one (launch gets the app's flags). The app follows what this writes
// like another window's changes.
func ServeLocalMCP(ctx context.Context, web *laravel.App, in io.ReadCloser, out io.WriteCloser, launch func(args ...string) error) error {
	a := New("")
	a.web, a.ctx = web, web.Context(ctx)
	// Following other processes' changes wakes a wait on what the user does in the app.
	if err := a.startLocal(); err != nil {
		return err
	}
	if _, err := a.restore(); err != nil {
		logger.L.Warn("mcp: no GitHub sign-in; the pull request tools are unavailable", "err", err)
	}
	open := func(flag string) func(string) {
		return func(id string) {
			if err := launch(flag, id); err != nil {
				logger.L.Warn("mcp: could not start gitura to show "+id, "err", err)
			}
		}
	}
	server := a.newMCPServer(open("--open-guide"), open("--open-grill"))
	server.AddReceivingMiddleware(a.followSignIn)
	return server.Run(a.ctx, &mcp.IOTransport{Reader: in, Writer: out})
}

// followSignIn reads the stored GitHub sign-in before each pull request tool: the user signs in and out in the app,
// while this process lives as long as the agent's session.
func (a *App) followSignIn(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if call, ok := req.(*mcp.CallToolRequest); ok && call.Params != nil && slices.Contains(prtools.Tools, call.Params.Name) {
			if err := a.followStored(); err != nil {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
			}
		}
		return next(ctx, method, req)
	}
}
