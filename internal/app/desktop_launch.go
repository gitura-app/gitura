package app

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"app/internal/ghapi"
	"app/internal/gitlocal"
	"app/internal/logger"
	"app/internal/model"
)

type launchTarget struct {
	dir, repo, ref string
	local, tour    bool
	// guideID and grillID are a stored guided review or design grill to show.
	guideID, grillID string
	// inbox shows the inbox.
	inbox bool
	// proposals shows the conversation of the PR, where replies agents proposed wait.
	proposals bool
}

// Launch is what the command line asked to open: a PR, local changes at LocalPath, the guided review
// GuideID (imported from a tour.json file or started by an agent), the design grill GrillID, or the inbox.
// Proposals opens the PR on its conversation.
type Launch struct {
	PR        *model.PullRequestSummary `json:"pr,omitempty"`
	LocalPath string                    `json:"local_path,omitempty"`
	GuideID   string                    `json:"guide_id,omitempty"`
	GrillID   string                    `json:"grill_id,omitempty"`
	Inbox     bool                      `json:"inbox,omitempty"`
	Proposals bool                      `json:"proposals,omitempty"`
}

type launchArgs struct {
	target           *launchTarget
	newWindow, focus bool
}

// parseArgs reads `[--new-window | --focus] [--repo owner/repo] [PR number | branch]`,
// `[--new-window | --focus] --local [path]` or `[--new-window | --focus] --tour file`; dir is the
// directory whose origin remote names the repository when --repo is absent, the default --local
// path, and what a relative tour path is relative to.
func parseArgs(args []string, dir string, usage io.Writer) (launchArgs, error) {
	fs := flag.NewFlagSet("gitura", flag.ContinueOnError)
	fs.SetOutput(usage)
	repo := fs.String("repo", "", "`owner/repo` of the PR (default: the origin remote of the current directory)")
	newWindow := fs.Bool("new-window", false, "open a separate window instead of reusing the running one")
	focus := fs.Bool("focus", false, "open the PR or local changes in a separate window that shows only that review")
	local := fs.Bool("local", false, "review the local changes of the repository at `path` (default: the current directory)")
	tour := fs.String("tour", "", "open the guided review in tour.json `file`")
	openGuide := fs.String("open-guide", "", "show the stored guided review `id` (gitura mcp uses it while the app is closed)")
	openGrill := fs.String("open-grill", "", "show the stored design grill `id` (gitura mcp uses it while the app is closed)")
	fs.Usage = func() {
		if _, err := fmt.Fprintln(fs.Output(), "Usage: gitura [--new-window | --focus] [--repo owner/repo] [PR number | branch]\n       gitura [--new-window | --focus] --local [path]\n       gitura [--new-window | --focus] --tour file\n       gitura mcp [--server URL]   (MCP server for agents, on stdio; --server relays to a gitura server)\n       gitura inbox post|close|list   (the inbox, for scripts; gitura inbox --help)\n       gitura embed [--ancestors origins] [--idle 30s]   (the UI on a local port, for a page in another program)"); err == nil {
			fs.PrintDefaults()
		}
	}
	if err := fs.Parse(args); err != nil {
		return launchArgs{}, err
	}
	target, err := pickLaunch(fs, dir, *repo, *tour, *local, *openGuide, *openGrill)
	if err == nil && *focus && target == nil {
		err = fmt.Errorf("--focus needs a PR, --local or --tour")
	}
	if err != nil {
		_, _ = fmt.Fprintln(fs.Output(), err)
		return launchArgs{}, err
	}
	return launchArgs{target: target, newWindow: *newWindow || *focus, focus: *focus}, nil
}

// pickTarget is what the parsed flags and arguments in fs ask to open; nil for nothing.
func pickTarget(fs *flag.FlagSet, dir, repo, tour string, local bool) (*launchTarget, error) {
	switch {
	case tour != "":
		if local || repo != "" || fs.NArg() > 0 {
			return nil, fmt.Errorf("--tour can't be combined with --local, --repo or a PR")
		}
		return &launchTarget{dir: dir, ref: tour, tour: true}, nil
	case local:
		if repo != "" {
			return nil, fmt.Errorf("--repo and --local can't be combined")
		}
		return &launchTarget{dir: dir, ref: fs.Arg(0), local: true}, nil
	case fs.Arg(0) != "":
		return &launchTarget{dir: dir, repo: repo, ref: fs.Arg(0)}, nil
	}
	return nil, nil
}

// pickLaunch is pickTarget, or the stored guided review or design grill --open-guide or --open-grill asks to
// show, which can't be combined with anything else.
func pickLaunch(fs *flag.FlagSet, dir, repo, tour string, local bool, guideID, grillID string) (*launchTarget, error) {
	if guideID == "" && grillID == "" {
		return pickTarget(fs, dir, repo, tour, local)
	}
	if repo != "" || tour != "" || local || fs.NArg() > 0 || (guideID != "" && grillID != "") {
		return nil, fmt.Errorf("--open-guide and --open-grill can't be combined with each other or anything else to open")
	}
	return &launchTarget{guideID: guideID, grillID: grillID}, nil
}

// ConfigureLaunch applies the command line: it queues the PR or local changes to open and, unless
// --new-window or --focus is given, makes later launches hand their PR to this window and exit.
// It returns flag.ErrHelp for -h.
func ConfigureLaunch(opts *application.Options, a *App, args []string, dir string, usage io.Writer) error {
	la, err := parseArgs(args, dir, usage)
	if err != nil {
		return err
	}
	a.launch.Store(la.target)
	a.focus = la.focus
	if la.newWindow {
		return nil
	}
	a.serveMCP = true
	opts.SingleInstance = &application.SingleInstanceOptions{
		UniqueID:               "gitura",
		OnSecondInstanceLaunch: a.secondInstance,
		AdditionalData:         map[string]string{activationTokenKey: activationToken(launchEnv())},
	}
	return nil
}

const activationTokenKey = "activationToken"

// launchEnv is the environment this process was started with: GTK4 unsets the activation
// variables in a library constructor, before main runs, so os.Getenv no longer sees them.
func launchEnv() []string {
	b, err := os.ReadFile("/proc/self/environ")
	if err != nil {
		return os.Environ()
	}
	return strings.Split(string(b), "\x00")
}

// activationToken is the token a launcher gave this process to raise its window: Wayland's
// xdg-activation token, or the X11 startup ID.
func activationToken(env []string) string {
	var startupID string
	for _, kv := range env {
		if t, ok := strings.CutPrefix(kv, "XDG_ACTIVATION_TOKEN="); ok && t != "" {
			return t
		}
		if t, ok := strings.CutPrefix(kv, "DESKTOP_STARTUP_ID="); ok {
			startupID = t
		}
	}
	return startupID
}

// secondInstance runs when another launch handed over its command line; that process
// already validated it, so a parse error here is only logged.
func (a *App) secondInstance(data application.SecondInstanceData) {
	if w, ok := mainWindow(); ok {
		w.UnMinimise()
		w.Show()
		w.Focus()
		if token := data.AdditionalData[activationTokenKey]; token != "" {
			activateWindow(w, token)
		}
	}
	args := data.Args
	if len(args) > 0 {
		args = args[1:] // Wails v3 passes the whole os.Args, executable included
	}
	la, err := parseArgs(args, data.WorkingDir, io.Discard)
	if err != nil {
		logger.L.Warn("second instance: bad arguments", "args", data.Args, "err", err)
		return
	}
	if la.target != nil {
		a.launch.Store(la.target)
		a.emit("launch")
	}
}

// IsFocused reports whether this window was opened with --focus, so it shows only the launched review.
func (a *App) IsFocused() bool {
	return a.focus
}

// TakeLaunch resolves what the command line asked to open; it returns nil when there is
// nothing or it was already taken. "launch" is emitted when a later launch queues one.
//
// Error prefixes: "auth:", "validation:", "git:", "notfound:", "github:", "db:", "io:".
func (a *App) TakeLaunch() (*Launch, error) {
	if a.github() == nil {
		return nil, fmt.Errorf("auth: not authenticated")
	}
	t := a.launch.Swap(nil)
	if t == nil {
		return nil, nil
	}
	if t.guideID != "" || t.grillID != "" || t.inbox {
		return &Launch{GuideID: t.guideID, GrillID: t.grillID, Inbox: t.inbox}, nil
	}
	if t.tour {
		id, err := a.importGuide(absIn(t.dir, t.ref))
		if err != nil {
			return nil, err
		}
		return &Launch{GuideID: id}, nil
	}
	if t.local {
		return a.launchLocal(t)
	}
	pr, err := a.resolveLaunchPR(t)
	if err != nil {
		return nil, err
	}
	return &Launch{PR: pr, Proposals: t.proposals}, nil
}

// launchLocal opens the local checkout t names, or the open PR for its branch when everything is pushed.
func (a *App) launchLocal(t *launchTarget) (*Launch, error) {
	dir, err := gitlocal.TopLevel(a.ctx, absIn(t.dir, t.ref))
	if err != nil {
		return nil, err
	}
	if pr := a.openPRForPushedBranch(dir); pr != nil {
		return &Launch{PR: pr}, nil
	}
	return &Launch{LocalPath: dir}, nil
}

// openPRForPushedBranch returns the open PR for dir's branch when everything local is
// committed and pushed, so there is nothing to review beyond the PR; nil otherwise.
func (a *App) openPRForPushedBranch(dir string) *model.PullRequestSummary {
	branch, ok := gitlocal.PushedBranch(a.ctx, dir)
	if !ok {
		return nil
	}
	pr, err := a.resolveLaunchPR(&launchTarget{dir: dir, ref: branch})
	if err != nil {
		logger.L.Debug("local launch: no PR for pushed branch", "branch", branch, "err", err)
		return nil
	}
	if pr.State != "open" {
		return nil
	}
	return pr
}

func (a *App) resolveLaunchPR(t *launchTarget) (*model.PullRequestSummary, error) {
	owner, repo, ok := strings.Cut(t.repo, "/")
	if t.repo == "" {
		var err error
		if owner, repo, err = gitlocal.OriginRepo(a.ctx, t.dir); err != nil {
			return nil, err
		}
	} else if !ok || owner == "" || repo == "" {
		return nil, fmt.Errorf("validation: --repo must be owner/repo, got %q", t.repo)
	}

	number, err := strconv.Atoi(strings.TrimPrefix(t.ref, "#"))
	if err != nil {
		if number, err = ghapi.FindPRByBranch(a.ctx, a.github(), owner, repo, t.ref); err != nil {
			return nil, err
		}
	}
	return ghapi.FetchPR(a.ctx, a.github(), owner, repo, number)
}

// absIn is path resolved against dir when it is relative, made absolute against the working directory.
func absIn(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if abs, err := filepath.Abs(filepath.Join(dir, path)); err == nil {
		return abs
	}
	return filepath.Join(dir, path)
}
