// Package app holds the Wails-bound App: every exported App method is a frontend binding.
package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	laravel "go.laravel.com"
	"golang.org/x/oauth2"

	"app/internal/grill"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/logger"
	"app/internal/model"
	"app/internal/settings"
	"app/models"
)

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

// App is the main application struct exposed to Wails.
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

	// Authenticated GitHub client; nil until auth is complete.
	ghClient *github.Client
	// tokens is ghClient's token source, and tokenScope keeps its cached responses apart; see useToken.
	tokens     oauth2.TokenSource
	tokenScope string
	// prefs keeps the server user's preferences; nil on the desktop, which keeps them in settings.toml.
	prefs prefStore

	// Cached PR data populated by LoadPR.
	prOwner       string
	prRepo        string
	prNumber      int
	prCache       *model.PullRequestSummary
	threads       []model.CommentThreadDTO
	issueComments []model.IssueCommentDTO
	reviews       []model.ReviewDTO
	// commits is filled lazily by GetPRTimeline; cleared on LoadPR.
	commits []model.CommitDTO

	// prMu guards the loaded PR's identity above, its file state below from prFilesCache to subViewed and
	// the files it holds, and the pending review state; Wails runs bound calls concurrently, so each one
	// using that state holds prMu throughout.
	prMu sync.Mutex
	// loadGen numbers LoadPR calls, so a load that a later one overtook leaves the loaded PR alone.
	loadGen atomic.Int64
	// prFilesCache holds the raw CommitFile list from the GitHub ListFiles API.
	// Populated lazily by GetPRFiles; cleared on LoadPR.
	prFilesCache []*github.CommitFile
	// viewedFiles holds the files the user marked as viewed on GitHub; filled by GetViewedFiles.
	viewedFiles map[fileID]bool
	// prSubmodules holds the PR's submodule bumps by path, and prSubmoduleOf the bump each file
	// inside one belongs to; both are rebuilt with prFilesCache.
	prSubmodules  map[string]*prSubmodule
	prSubmoduleOf map[*github.CommitFile]*prSubmodule
	// subChanges caches fetched submodule bumps across LoadPR.
	subChanges subChangesCache
	// prFilesTruncated is set when the parent PR's file list hit prFileListCap, so bumps may be missing from it.
	prFilesTruncated bool
	// subViewed caches the loaded PR's viewed marks kept in the database (submodule files no
	// submodule PR can hold): file to the fingerprint of the change marked.
	subViewed map[fileID]string
	// headFiles caches GetFileAtHead across loads; it has its own lock, so reads don't hold prMu.
	headFiles fileCache
	// subReviewURLs are reviews SubmitReview already posted on submodule PRs while the parent
	// review has yet to go through.
	subReviewURLs []string
	// subCommentURLs are single comments SubmitReview already posted on submodule PRs, likewise.
	subCommentURLs []string
	// orphans are pending reviews failed submits left, on submodule PRs or the loaded one; the next submit deletes them first.
	orphans []orphanReview
	// claimed are the comments and reviews submits already count as posted, so no other draft's reconciliation adopts them.
	claimed map[claim]bool
	// uncertain maps the ID of each draft whose last send may have gone through, unconfirmed because the lookup failed,
	// to that send; the next submit looks for it where it went before doing anything else with the draft.
	uncertain map[int64]*uncertainError
	// parentAttempt is the loaded PR's review whose last send may have gone through, unconfirmed likewise, kept
	// even when it carried no drafts; the next submit looks for it before sending it again.
	parentAttempt *uncertainError
	// immediate maps each single comment PostImmediateComment sent whose outcome is unknown to that send; posting
	// the same comment again looks for it first.
	immediate map[immediateKey]*uncertainError
	// draftSeq numbers pending drafts for DraftCommentDTO.ID.
	draftSeq int64

	// Pending review state. pendingReviewID is 0 when no pending review exists.
	pendingReviewID int64
	pendingComments []model.DraftCommentDTO
	// pendingHeadSHA is the commit the drafts' line numbers refer to; the PR head can move before submit.
	pendingHeadSHA string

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

	// local is set while reviewing a local checkout instead of a PR; see StartLocalReview.
	local atomic.Pointer[localReview]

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
	deviceCode string
	// login is the authenticated user's login, "" until viewerLogin or GetAuthState reads it.
	login string
}

// New creates an App that authenticates with the given GitHub OAuth app client ID.
func New(clientID string) *App {
	return &App{
		clientID:   clientID,
		runCancels: make(map[string]context.CancelFunc),
	}
}

// Configure wires a's asset proxy and the Laravel application web, which answers the frontend's JSON routes
// under UIPrefix, into opts; it is a function, not a method, so Wails doesn't bind it.
func Configure(opts *application.Options, a *App, web *laravel.App) {
	a.web = web
	configureNotices(opts, a)
	proxy := assetProxyMiddleware(a)
	opts.Assets.Middleware = func(next http.Handler) http.Handler {
		assets := proxy(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, UIPrefix+"/") {
				web.ServeHTTP(w, r)
				return
			}
			assets.ServeHTTP(w, r)
		})
	}
}

// ServiceStartup is called by Wails when the application starts; Wails does not bind it.
// The context is cancelled on shutdown.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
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
	return nil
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

// viewerLogin returns the authenticated user's login, fetched once per client.
func (a *App) viewerLogin() (string, error) {
	if a.login == "" {
		u, _, err := a.ghClient.Users.Get(a.ctx, "")
		if err != nil {
			return "", fmt.Errorf("github: get authenticated user: %w", err)
		}
		a.login = u.GetLogin()
	}
	return a.login, nil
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
	Inbox, Guides, Grills guide.Limits
}

// ForUser returns an App serving user's data in the server build; ctx carries the Laravel application and lasts
// as long as the App, quotas cap what the user stores, and emit delivers its events to the user's event streams.
// It is a function, not a method, so Wails doesn't bind it.
func ForUser(ctx context.Context, clientID string, user *models.User, quotas Quotas, emit func(name string, data any)) *App {
	a := New(clientID)
	a.ctx = ctx
	a.Emit = emit
	a.prefs = userPrefs{ctx: ctx, user: user.ID}
	a.openInbox(user.ID)
	a.openGuides(user.ID)
	a.openGrills(user.ID)
	a.inbox.Limits, a.guides.Limits, a.grills.Limits = quotas.Inbox, quotas.Guides, quotas.Grills
	if user.GitHubToken != nil {
		if err := a.useToken(user.GitHubToken.Value); err != nil {
			logger.L.Warn("auth: GitHub client unavailable", "user", user.ID, "err", err)
		}
	}
	return a
}
