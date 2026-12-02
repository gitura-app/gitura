package app

import (
	"context"
	"database/sql"

	"gitura/internal/guide"
	"gitura/internal/logger"
	"gitura/internal/model"
)

// startGuides opens the guided review store and, on the window that serves agents, the MCP socket.
func (a *App) startGuides(ctx context.Context, sqlDB *sql.DB) {
	a.guides = guide.NewStore(sqlDB)
	a.guides.OnChange = func(id string) { a.emit("guide:updated", model.GuideUpdate{ReviewID: id}) }
	if !a.serveMCP {
		return
	}
	path, err := guide.SocketPath()
	if err != nil {
		logger.L.Warn("guide: no socket path; agents can't connect", "err", err)
		return
	}
	ln, err := guide.Listen(path)
	if err != nil {
		logger.L.Warn("guide: can't listen; agents can't connect", "path", path, "err", err)
		return
	}
	logger.L.Info("guide: serving MCP", "path", path)
	go guide.Serve(ctx, ln, guide.NewMCPServer(a.guides, a.openGuide))
}

// openGuide brings the window forward and asks the frontend to show guided review id.
func (a *App) openGuide(id string) {
	a.guideOpen.Store(&id)
	if w, ok := mainWindow(); ok {
		w.UnMinimise()
		w.Show()
		w.Focus()
	}
	a.emit("guide:open")
}
