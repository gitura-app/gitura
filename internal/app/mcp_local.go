package app

import (
	"context"
	"io"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"

	"app/internal/logger"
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
	// The user signs in and out in the app, while this process lives as long as the agent's session.
	server.AddReceivingMiddleware(beforePRTools(a.followStored))
	return server.Run(a.ctx, &mcp.IOTransport{Reader: in, Writer: out})
}
