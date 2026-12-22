// Package app holds App, one user's workspace behind the JSON routes and the MCP tools, and Desktop, the Wails
// service that binds the few methods only the desktop window calls.
package app

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	laravel "go.laravel.com"

	"app/internal/agentstore"
	"app/internal/grill"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/logger"
	"app/internal/model"
	"app/internal/proposal"
	"app/internal/prwatch"
	"app/internal/review"
	"app/internal/settings"
	"app/models"
)

// desktopPRPoll is how often the desktop checks the pull requests on screen for changes.
const desktopPRPoll = 30 * time.Second

// UIPrefix starts the frontend's JSON routes, which the Laravel application answers; keep in step with
// routes.UIPrefix.
const UIPrefix = "/ui"

// MainWindow names the app's only window.
const MainWindow = "main"

func init() {
	application.RegisterEvent[model.RunResult]("command:run:pending")
	application.RegisterEvent[model.RunResult]("command:run:complete")
	application.RegisterEvent[model.RunOutput]("command:run:output")
	application.RegisterEvent[model.LoadProgress]("pr:load-progress")
	application.RegisterEvent[model.PRUpdate]("pr:updated")
	application.RegisterEvent[model.ProposalUpdate]("proposal:updated")
	application.RegisterEvent[application.Void]("launch")
	application.RegisterEvent[application.Void]("auth:device-flow-complete")
	application.RegisterEvent[application.Void]("auth:device-flow-expired")
	application.RegisterEvent[application.Void]("local:changed")
	application.RegisterEvent[model.GuideUpdate]("guide:updated")
	application.RegisterEvent[application.Void]("guide:open")
	application.RegisterEvent[model.GrillUpdate]("grill:updated")
	application.RegisterEvent[application.Void]("grill:open")
	application.RegisterEvent[model.InboxUpdate]("inbox:updated")
}

// App is one user's workspace: the local user on the desktop, or one signed-in user in the server build.
type App struct {
	// ctx carries the Laravel application web, whose database the stores use.
	ctx context.Context
	web *laravel.App
	// user is the ID of the user whose data this App serves: the local user on the desktop.
	user int64
	// Emit, when set, delivers the frontend's events instead of Wails: the server build's event streams.
	Emit func(name string, data any)
	// Push, when set, sends the notices the user keeps on as web push instead of desktop notifications.
	Push func(model.Notice)
	// notifier shows desktop notifications; nil in the server build.
	notifier *notifications.NotificationService
	// notices queues desktop notifications for showNotices; nil in the server build.
	notices chan model.Notice

	// clientID is the GitHub OAuth app client ID used for the device flow.
	clientID string

	// account is the GitHub sign-in, nil until auth is complete; read it through github, gitHubHTTP and viewerLogin.
	account atomic.Pointer[account]
	// storedMu keeps signing out from crossing a sign-in from the stored token, which would undo it.
	storedMu sync.Mutex
	// last is the latest sign-in, kept once signed out; guarded by storedMu.
	last *account
	// prefs keeps the server user's preferences; nil on the desktop, which keeps them in settings.toml.
	prefs prefStore

	// reviews holds the review engines, and watcher follows the pull requests on screen; engines builds both on first
	// use, which comes after startup or ForUser has set ctx and user.
	reviews     *review.Sessions
	watcher     *prwatch.Watcher
	enginesOnce sync.Once
	// PRPoll is how often the pull requests on screen are checked for changes; 0 never.
	PRPoll time.Duration
	// Listening reports whether anyone receives this App's events; nil when the desktop window does.
	Listening func() bool

	// configMu orders setters' read-change-save on settings.toml.
	configMu sync.Mutex
	// cfg is the cached settings.toml, nil until loadConfig. A snapshot is swapped whole and never
	// changed, so readers need no lock; read it once through conf() per use.
	cfg atomic.Pointer[settings.Config]
	// cfgFallback is set while cfg is the empty stand-in loadConfig caches for a settings.toml it couldn't read.
	cfgFallback atomic.Bool

	// repoIndex caches gitlocal.FindRepos over projectDirs; repoIndexAt is when it was built.
	repoIndexMu sync.Mutex
	repoIndex   map[string]string
	repoIndexAt time.Time

	// runCancels maps run IDs to their context cancel functions, allowing
	// in-flight commands to be stopped via CancelRun.
	runCancelsMu sync.Mutex
	runCancels   map[string]context.CancelFunc

	// assets serves the /__avatar and /__markdown-image proxies; see AssetProxy.
	assetsOnce sync.Once
	assets     http.Handler

	// launch is the PR or local checkout to open once signed in; a second launch sets it from another goroutine.
	launch atomic.Pointer[launchTarget]
	// focus hides navigation away from the launched review; set once by ConfigureLaunch.
	focus bool
	// serveMCP is set by ConfigureLaunch on the window later launches hand off to, which alone serves agents.
	serveMCP bool

	// guides stores guided reviews; nil when the local user could not be loaded.
	guides *guide.Store
	// guideOpen is the guided review to show next; see TakeGuideOpen.
	guideOpen atomic.Pointer[string]
	// grills stores the user's design grills; nil when the local user could not be loaded.
	grills *grill.Store
	// proposals stores the replies agents propose to review threads; nil when the local user could not be loaded.
	proposals *proposal.Store
	// grillOpen is the design grill to show next; see TakeGrillOpen.
	grillOpen atomic.Pointer[string]
	// inbox stores the decisions agents ask the user for; nil when the state database could not be opened.
	inbox *inbox.Store
	// followed is the gitura server the desktop follows, whose inbox, guided reviews and design grills the app
	// shows instead of its own; nil when it follows none, and always on the server build.
	followed atomic.Pointer[followed]
	// serverMu serializes connecting and disconnecting, so the server setting, the server followed and the
	// bridge's sign-in can't disagree.
	serverMu sync.Mutex
	// serverGen counts connects and disconnects started; a connect whose sign-in finishes after a later one began
	// gives way to it.
	serverGen atomic.Uint64
	// agents is the server build's MCP server for this user's agents, built on first use; see AgentServer.
	agents     *mcp.Server
	agentsOnce sync.Once
	// publishMu serializes PublishGuideReview from its duplicate check to recording the post.
	publishMu sync.Mutex
	// postReceipts holds, by review and PR key, the URL of a post GitHub confirmed but the store failed to
	// record, so the next publish records it instead of posting again. Guarded by publishMu.
	postReceipts map[string]string

	// Device-flow state, held in memory only during the OAuth flow.
	deviceCode atomic.Pointer[string]
}

// New creates an App that authenticates with the given GitHub OAuth app client ID.
func New(clientID string) *App {
	return &App{
		clientID:   clientID,
		PRPoll:     desktopPRPoll,
		runCancels: make(map[string]context.CancelFunc),
	}
}

// Configure wires the Laravel application web, which answers the frontend's JSON routes under UIPrefix and its
// image proxies, into opts.
func Configure(opts *application.Options, a *App, web *laravel.App) {
	a.web = web
	configureNotices(opts, a)
	opts.Assets.Middleware = func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if Routed(r.URL.Path) {
				web.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Routed reports whether the Laravel application answers path p; the built frontend answers the rest.
func Routed(p string) bool {
	return strings.HasPrefix(p, UIPrefix+"/") || p == "/__avatar" || p == "/__markdown-image"
}

// StartEmbedded starts a, whose Emit must be set, for `gitura embed` over web: as the desktop window's App, but without
// a window, notifications or agents to serve. ctx is cancelled on shutdown.
func StartEmbedded(ctx context.Context, a *App, web *laravel.App) {
	a.web = web
	a.startup(ctx)
	// A program that calls the routes itself never asks for the sign-in state first, as the frontend does.
	if _, err := a.restore(); err != nil {
		logger.L.Warn("could not restore the GitHub sign-in", "err", err)
	}
}

// startup starts the desktop window's App; ctx is cancelled on shutdown.
func (a *App) startup(ctx context.Context) {
	a.ctx = a.web.Context(ctx)
	logger.L.Info("app started", "client_id", a.clientID)
	if err := a.startLocal(); err != nil {
		logger.L.Warn("could not load the local user; the inbox, guided reviews and grills are unavailable", "err", err)
	} else {
		a.serveAgents(a.ctx)
	}
	a.startFollowing()

	// Pre-warm config so the first LoadPR call is fast.
	if err := a.loadConfig(); err != nil {
		logger.L.Warn("failed to pre-load config", "err", err)
	}
}

// loadConfig loads the full settings config from disk if not yet loaded.
// It is safe to call multiple times; subsequent calls are no-ops.
func (a *App) loadConfig() error {
	if a.cfg.Load() != nil {
		return nil
	}
	cfg, err := settings.Load()
	if err != nil {
		if a.cfg.CompareAndSwap(nil, &settings.Config{IgnoredCommenters: []model.IgnoredCommenterDTO{}, Commands: []model.CommandDTO{}}) {
			a.cfgFallback.Store(true)
		}
		return err
	}
	// CompareAndSwap: a setter that saved while this read ran has already cached the newer config.
	a.cfg.CompareAndSwap(nil, &cfg)
	logger.L.Debug("config loaded",
		"ignored_commenters", len(cfg.IgnoredCommenters),
		"commands", len(cfg.Commands),
	)
	return nil
}

// conf returns the cached settings snapshot, empty before loadConfig. Callers must not change it.
func (a *App) conf() *settings.Config {
	if c := a.cfg.Load(); c != nil {
		return c
	}
	return &settings.Config{}
}

// applyConfig caches cfg. When the project folders change, it swaps the snapshot and drops the
// repo index together under repoIndexMu, so a lookup never pairs the new folders with the old index.
// Callers hold configMu.
func (a *App) applyConfig(cfg settings.Config) {
	a.cfgFallback.Store(false)
	old := a.cfg.Load()
	if old != nil && slices.Equal(old.ProjectDirs, cfg.ProjectDirs) {
		a.cfg.Store(&cfg)
		return
	}
	a.repoIndexMu.Lock()
	defer a.repoIndexMu.Unlock()
	a.cfg.Store(&cfg)
	a.repoIndex, a.repoIndexAt = nil, time.Time{}
}

// updateConfig applies fn to the settings on disk, not the in-memory copy, so a change another
// window saved meanwhile is kept, then refreshes the in-memory copy from the result.
// Errors from fn come back as is; others are prefixed "settings:".
func (a *App) updateConfig(fn func(*settings.Config) error) (settings.Config, error) {
	a.configMu.Lock()
	defer a.configMu.Unlock()
	cfg, err := settings.Update(fn)
	if err != nil {
		return settings.Config{}, err
	}
	a.applyConfig(cfg)
	return cfg, nil
}

// Reviews returns the review engines: one per pull request, and the local checkout's.
func (a *App) Reviews() *review.Sessions {
	a.engines()
	return a.reviews
}

// watch returns the watcher of the pull requests on screen.
func (a *App) watch() *prwatch.Watcher {
	a.engines()
	return a.watcher
}

func (a *App) engines() {
	a.enginesOnce.Do(func() {
		a.watcher = &prwatch.Watcher{
			Ctx: a.ctx, Every: a.PRPoll, Fetch: a.fetchStatuses, Listening: a.Listening,
			Changed: func(s model.PRStatus) {
				a.emit("pr:updated", model.PRUpdate{Owner: s.Owner, Repo: s.Repo, Number: s.Number, Status: s})
			},
		}
		a.reviews = review.NewSessions(review.Deps{
			Ctx: a.ctx, User: a.user,
			Client:  a.github,
			HTTP:    a.gitHubHTTP,
			Login:   a.viewerLogin,
			Ignored: a.ignoredLogins,
			Emit:    a.emit,
			Changed: a.watcher.Poke,
		})
	})
}

// emit sends a named event to the frontend, through Emit when set, else as a Wails event; data must match the
// type registered in init.
func (a *App) emit(name string, data ...any) {
	logger.L.Debug("emitting event", "event", name)
	if a.Emit != nil {
		var payload any
		if len(data) > 0 {
			payload = data[0]
		}
		a.Emit(name, payload)
		return
	}
	if wails := application.Get(); wails != nil {
		wails.Event.Emit(name, data...)
	}
}

// raiseWindow brings the app window forward, when there is one.
func raiseWindow() {
	if w, ok := mainWindow(); ok {
		w.UnMinimise()
		w.Show()
		w.Focus()
	}
}

// mainWindow returns the app window; ok is false before the Wails app exists (e.g. in tests).
func mainWindow() (application.Window, bool) {
	wails := application.Get()
	if wails == nil {
		return nil, false
	}
	return wails.Window.GetByName(MainWindow)
}

// Quotas cap what one server user stores; the desktop has none.
type Quotas struct {
	Inbox, Guides, Grills, Proposals agentstore.Limits
}

// ForUser returns an App serving user's data in the server build; ctx carries the Laravel application and lasts
// as long as the App, quotas cap what the user stores, and emit delivers its events to the user's event streams.
func ForUser(ctx context.Context, clientID string, user *models.User, quotas Quotas, emit func(name string, data any)) *App {
	a := New(clientID)
	a.ctx = ctx
	a.Emit = emit
	a.prefs = userPrefs{ctx: ctx, user: user.ID}
	a.openInbox(user.ID)
	a.openGuides(user.ID)
	a.openGrills(user.ID)
	a.openProposals(user.ID)
	a.inbox.Limits, a.guides.Limits, a.grills.Limits, a.proposals.Limits = quotas.Inbox, quotas.Guides, quotas.Grills, quotas.Proposals
	if user.GitHubToken != nil {
		if err := a.useToken(user.GitHubToken.Value); err != nil {
			logger.L.Warn("auth: GitHub client unavailable", "user", user.ID, "err", err)
		}
	}
	return a
}
