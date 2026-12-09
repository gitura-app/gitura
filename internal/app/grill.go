package app

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"app/internal/grill"
	"app/internal/model"
)

// openGrill brings the window forward and asks the frontend to show design grill id.
func (a *App) openGrill(id string) {
	a.grillOpen.Store(&id)
	if w, ok := mainWindow(); ok {
		w.UnMinimise()
		w.Show()
		w.Focus()
	}
	a.emit("grill:open")
}

// openGrills opens user's design grills as the ones a serves.
func (a *App) openGrills(user int64) {
	a.grills = grill.NewStore(user)
	a.grills.OnChange = func(id string) { a.emit("grill:updated", model.GrillUpdate{SessionID: id}) }
}

// grillStore returns the design grill store, or a "db:" error when the state database is unavailable.
func (a *App) grillStore() (*grill.Store, error) {
	if a.grills == nil {
		return nil, fmt.Errorf("db: state database is not available")
	}
	return a.grills, nil
}

// TakeGrillOpen returns the design grill an agent asked to show, once; "" when none. "grill:open" is
// emitted when one is queued.
func (a *App) TakeGrillOpen() string {
	if id := a.grillOpen.Swap(nil); id != nil {
		return *id
	}
	return ""
}

// ListGrills returns every design grill, most recently changed first.
//
// Error prefix: "db:".
func (a *App) ListGrills() ([]model.GrillSummary, error) {
	s, err := a.grillStore()
	if err != nil {
		return nil, err
	}
	return s.List(a.ctx)
}

// GetGrill returns a design grill with its questions, discussions, visual and staged changes.
//
// Error prefixes: "db:", "notfound:".
func (a *App) GetGrill(id string) (model.GrillSession, error) {
	s, err := a.grillStore()
	if err != nil {
		return model.GrillSession{}, err
	}
	return s.Get(a.ctx, id)
}

// DeleteGrill removes a design grill.
//
// Error prefix: "db:".
func (a *App) DeleteGrill(id string) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Delete(a.ctx, id)
}

// StageGrillAction adds an answer, note, defer or visual feedback to what waits to be sent; a question's
// answer or defer replaces the one staged before it.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) StageGrillAction(id string, action model.GrillAction) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Stage(a.ctx, id, action)
}

// UnstageGrillAction drops one staged change.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) UnstageGrillAction(id, actionID string) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Unstage(a.ctx, id, actionID)
}

// DiscardGrillQuestion drops every staged change on a question.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) DiscardGrillQuestion(id, questionID string) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Discard(a.ctx, id, questionID)
}

// SendGrill sends the staged changes to the agent; finish adds a request to write the design doc and end
// the grill.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) SendGrill(id string, finish bool) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Send(a.ctx, id, finish)
}

// AskGrill sends one question about a grill question to the agent at once.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) AskGrill(id, questionID, text string) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Ask(a.ctx, id, questionID, text)
}

// ExploreGrill asks the agent to compare a question's options.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) ExploreGrill(id, questionID string) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Explore(a.ctx, id, questionID)
}

// VisualizeGrill asks the agent to draw the grill's visual, or redraw it with the latest decisions.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) VisualizeGrill(id string) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.Visualize(a.ctx, id)
}

// SetGrillSubagent records whether the agent should draw and research in a subagent.
//
// Error prefixes: "db:", "notfound:".
func (a *App) SetGrillSubagent(id string, on bool) error {
	s, err := a.grillStore()
	if err != nil {
		return err
	}
	return s.SetUseSubagent(a.ctx, id, on)
}

// OpenGrillDoc opens a grill's design doc in the system's default app.
//
// Error prefixes: "db:", "notfound:", "io:".
func (a *App) OpenGrillDoc(id string) error {
	path, err := a.grillDocPath(id)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("notfound: %w", err)
	}
	if err := application.Get().Browser.OpenFile(path); err != nil {
		return fmt.Errorf("io: %w", err)
	}
	return nil
}

const maxGrillDocBytes = 1 << 20

// GrillDoc returns a grill's design doc as markdown, for a browser that OpenGrillDoc can't open it in.
//
// Error prefixes: "db:", "notfound:", "io:", "validation:".
func (a *App) GrillDoc(id string) (string, error) {
	path, err := a.grillDocPath(id)
	if err != nil {
		return "", err
	}
	// #nosec G304 -- the path the grill's agent wrote its design doc to, read as this user.
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("notfound: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxGrillDocBytes+1))
	if err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	if len(data) > maxGrillDocBytes {
		return "", fmt.Errorf("validation: the design doc is larger than %d bytes", maxGrillDocBytes)
	}
	return string(data), nil
}

func (a *App) grillDocPath(id string) (string, error) {
	s, err := a.grillStore()
	if err != nil {
		return "", err
	}
	return s.DocPath(a.ctx, id)
}
