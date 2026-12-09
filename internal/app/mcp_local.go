package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"

	"app/internal/db"
	"app/internal/grill"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/logger"
	"app/models"
)

// ServeLocalMCP serves the agents' MCP server on in and out straight over the state database, for when no app
// is listening on the socket: posting to the inbox then never starts the app, while starting a guided review
// or design grill launches it showing that one (launch gets the app's flags). The app follows what this writes
// like another window's changes. It is a function, not a method, so Wails doesn't bind it.
func ServeLocalMCP(ctx context.Context, web *laravel.App, in io.ReadCloser, out io.WriteCloser, launch func(args ...string) error) error {
	ctx = web.Context(ctx)
	u, err := models.LocalUser(ctx)
	if err != nil {
		return err
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	sqlDB, err := db.Open(cacheDir)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	open := func(flag string) func(string) {
		return func(id string) {
			if err := launch(flag, id); err != nil {
				logger.L.Warn("mcp: could not start gitura to show "+id, "err", err)
			}
		}
	}
	// Following other processes' changes wakes a wait on what the user does in the app.
	guides, grills, box := guide.NewStore(sqlDB), grill.NewStore(sqlDB), inbox.NewStore(u.ID)
	guides.Follow(ctx, time.Second)
	grills.Follow(ctx, time.Second)
	box.Follow(ctx, time.Second)
	server := guide.NewMCPServer(guides, open("--open-guide"), grill.MCPTools(grills, open("--open-grill")), inbox.MCPTools(box))
	return server.Run(ctx, &mcp.IOTransport{Reader: in, Writer: out})
}
