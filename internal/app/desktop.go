package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"app/internal/model"
)

// Desktop is the desktop window's Wails service. Wails binds every exported method, so it exports only what
// needs the desktop (dialogs, the window, local checkouts, commands, the device flow and the server link);
// everything else reaches App through the JSON routes.
type Desktop struct {
	// app is a field, not embedded: embedding would promote, and so bind, every App method.
	app *App
}

// NewDesktop returns the Wails service binding a's desktop methods.
func NewDesktop(a *App) *Desktop {
	return &Desktop{app: a}
}

// ServiceStartup is called by Wails when the application starts; Wails does not bind it.
// The context is cancelled on shutdown.
func (d *Desktop) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	d.app.startup(ctx)
	return nil
}

// StartDeviceFlow initiates GitHub OAuth device flow.
func (d *Desktop) StartDeviceFlow() (model.DeviceFlowInfo, error) { return d.app.StartDeviceFlow() }

// PollDeviceFlow polls GitHub for token completion and signs in on success.
func (d *Desktop) PollDeviceFlow() (model.PollResult, error) { return d.app.PollDeviceFlow() }

// IsFocused reports whether this window was opened with --focus, so it shows only the launched review.
func (d *Desktop) IsFocused() bool { return d.app.IsFocused() }

// TakeLaunch resolves what the command line asked to open; nil when there is nothing or it was already taken.
func (d *Desktop) TakeLaunch() (*Launch, error) { return d.app.TakeLaunch() }

// WindowButtons lists the title strip's window buttons the window manager wants shown.
func (d *Desktop) WindowButtons() []string { return d.app.WindowButtons() }

// ListSystemFonts returns the font families installed on the system.
func (d *Desktop) ListSystemFonts() ([]string, error) { return d.app.ListSystemFonts() }

// OpenFolderPicker opens a native folder picker and returns the chosen directory, "" when cancelled.
func (d *Desktop) OpenFolderPicker(title string, defaultDir string) (string, error) {
	return d.app.OpenFolderPicker(title, defaultDir)
}

// GetServerLink returns the gitura server the app follows and whether it is signed in to it.
func (d *Desktop) GetServerLink() (model.ServerLink, error) { return d.app.GetServerLink() }

// ConnectServer signs the app in to the gitura server at url and follows it.
func (d *Desktop) ConnectServer(url string) (model.ServerLink, error) {
	return d.app.ConnectServer(url)
}

// DisconnectServer signs the app out of the server it follows and stops following it.
func (d *Desktop) DisconnectServer() error { return d.app.DisconnectServer() }

// GetCommands returns the configured commands.
func (d *Desktop) GetCommands() ([]model.CommandDTO, error) { return d.app.GetCommands() }

// GetCommandVariables lists the PR and comment placeholders a command can use.
func (d *Desktop) GetCommandVariables() []model.CommandVariableDTO {
	return d.app.GetCommandVariables()
}

// GetDefaultCommands returns the default command name for each run target kind that has one.
func (d *Desktop) GetDefaultCommands() (map[string]string, error) { return d.app.GetDefaultCommands() }

// SetDefaultCommand sets name as the default command for kind; "" clears it.
func (d *Desktop) SetDefaultCommand(kind, name string) error {
	return d.app.SetDefaultCommand(kind, name)
}

// AddCommand adds a command and returns the updated list.
func (d *Desktop) AddCommand(cmd model.CommandDTO) ([]model.CommandDTO, error) {
	return d.app.AddCommand(cmd)
}

// UpdateCommand replaces the command named name with cmd and returns the updated list.
func (d *Desktop) UpdateCommand(name string, cmd model.CommandDTO) ([]model.CommandDTO, error) {
	return d.app.UpdateCommand(name, cmd)
}

// RemoveCommand removes the command named name and returns the updated list.
func (d *Desktop) RemoveCommand(name string) ([]model.CommandDTO, error) {
	return d.app.RemoveCommand(name)
}

// RunCommands starts the named commands on input and returns their pending runs.
func (d *Desktop) RunCommands(commandNames []string, input string, runCtx model.RunContext) ([]model.RunResult, error) {
	return d.app.RunCommands(commandNames, input, runCtx)
}

// CancelRun stops an in-flight command by its run ID.
func (d *Desktop) CancelRun(runID string) error { return d.app.CancelRun(runID) }

// GetProjectDirs returns the folders searched for a PR's local clone.
func (d *Desktop) GetProjectDirs() ([]string, error) { return d.app.GetProjectDirs() }

// SetProjectDirs replaces the folders searched for a PR's local clone.
func (d *Desktop) SetProjectDirs(dirs []string) error { return d.app.SetProjectDirs(dirs) }

// GetPRLocalPath returns a PR's local checkout, "" when no clone is found.
func (d *Desktop) GetPRLocalPath(owner, repo string, number int) (string, error) {
	return d.app.GetPRLocalPath(owner, repo, number)
}

// SetPRLocalPath sets a PR's local checkout; "" clears it.
func (d *Desktop) SetPRLocalPath(owner, repo string, number int, localPath string) error {
	return d.app.SetPRLocalPath(owner, repo, number, localPath)
}

// StartLocalReview opens the changes in the local checkout at path against base for review, and returns the
// session's ID, for StopLocalReview.
func (d *Desktop) StartLocalReview(path, base string) (int64, error) {
	return d.app.Reviews().Local().StartLocalReview(path, base)
}

// StopLocalReview leaves the local review session StartLocalReview returned, unless another has replaced it.
func (d *Desktop) StopLocalReview(session int64) { d.app.Reviews().Local().StopLocalReview(session) }

// ResolveGuideLocal returns the local checkout for a guided review's stop, "" when there is none.
func (d *Desktop) ResolveGuideLocal(id, stopID string) (string, error) {
	return d.app.ResolveGuideLocal(id, stopID)
}

// ImportGuideFile asks for a tour.json file and starts a guided review from it; "" when cancelled.
func (d *Desktop) ImportGuideFile() (string, error) { return d.app.ImportGuideFile() }

// SaveGuideFile asks where to save a guided review as a tour.json file, with the reviewer's results when
// withResults is set; "" when cancelled.
func (d *Desktop) SaveGuideFile(id string, withResults bool) (string, error) {
	return d.app.SaveGuideFile(id, withResults)
}

// OpenGrillDoc opens a grill's design doc in the system's default app.
func (d *Desktop) OpenGrillDoc(id string) error { return d.app.OpenGrillDoc(id) }
