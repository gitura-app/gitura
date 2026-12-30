// Package services holds what gitura's handlers share across requests: each user's workspace and the live
// event hub.
package services

import (
	"context"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/agentstore"
	"app/internal/app"
	"app/internal/live"
	"app/internal/model"
	"app/internal/push"
	"app/models"
)

// Services are the application's shared services.
type Services struct {
	// Workspaces finds the App that holds a user's data and loaded state.
	Workspaces Workspaces
	// Live delivers events to the event streams of the server build and `gitura embed`; nil on the desktop, whose window
	// gets Wails events.
	Live *live.Hub
	// Guards are the open sign-up limits; zero on the desktop, which has none.
	Guards Guards
	// WebPush signs the server build's web push; web push is off when it isn't Enabled, as on the desktop.
	WebPush push.VAPID
}

// Guards are the server build's limits for open sign-up; a zero field is no limit.
type Guards struct {
	// PerMinute is each user's requests a minute on the /ui routes.
	PerMinute int
	// StrictPerMinute is each user's requests a minute that write or call GitHub, counted on top of PerMinute.
	StrictPerMinute int
	// SignInPerMinute is the requests a minute of each IPv4 address or IPv6 /64 network to the sign-in routes.
	SignInPerMinute int
	// MaxUsers is how many users may use the app; GitHub users past it are put on the waitlist.
	MaxUsers int
	// IdleDays is how long an account may go unused before it is deleted.
	IdleDays int
	// MaxWaitSeconds caps how long an agent's wait_for_* call on /mcp blocks; keep it under the host's request
	// timeout (Laravel Cloud's is at most 60 seconds).
	MaxWaitSeconds int
	// PRPoll is how often the pull requests a user has on screen are checked for changes; 0 never.
	PRPoll time.Duration
	// Quotas cap what each user stores.
	Quotas app.Quotas
}

// readGuards reads the open sign-up limits from env.
func readGuards(env *config.Env) Guards {
	return Guards{
		PerMinute:       env.Int("GITURA_RATE_PER_MINUTE", 300),
		StrictPerMinute: env.Int("GITURA_STRICT_RATE_PER_MINUTE", 60),
		SignInPerMinute: env.Int("GITURA_SIGNIN_RATE_PER_MINUTE", 10),
		MaxUsers:        env.Int("GITURA_MAX_USERS", 0),
		IdleDays:        env.Int("GITURA_IDLE_DAYS", 180),
		MaxWaitSeconds:  env.Int("GITURA_MCP_MAX_WAIT_SECONDS", 50),
		PRPoll:          time.Duration(max(env.Int("GITURA_PR_POLL_SECONDS", 60), 0)) * time.Second,
		Quotas: app.Quotas{
			Inbox:     agentstore.Limits{Open: env.Int("GITURA_MAX_OPEN_INBOX_ITEMS", 200), Bytes: env.Int("GITURA_MAX_INBOX_BODY_BYTES", 64<<10)},
			Guides:    agentstore.Limits{Open: env.Int("GITURA_MAX_OPEN_GUIDES", 50), Bytes: env.Int("GITURA_MAX_TOUR_BYTES", 256<<10)},
			Proposals: agentstore.Limits{Open: env.Int("GITURA_MAX_OPEN_REPLY_PROPOSALS", 500), Bytes: env.Int("GITURA_MAX_REPLY_PROPOSAL_BYTES", 64<<10)},
			Grills:    agentstore.Limits{Open: env.Int("GITURA_MAX_OPEN_GRILLS", 20), Bytes: env.Int("GITURA_MAX_VISUAL_BYTES", 1<<20)},
		},
	}
}

// readVAPID reads the web push keys from env; the subject defaults to the app's URL.
func readVAPID(env *config.Env, appURL string) push.VAPID {
	return push.VAPID{
		PublicKey:  env.String("GITURA_VAPID_PUBLIC_KEY", ""),
		PrivateKey: env.String("GITURA_VAPID_PRIVATE_KEY", ""),
		Subject:    env.String("GITURA_VAPID_SUBJECT", appURL),
	}
}

// Workspaces finds the App serving a user.
type Workspaces interface {
	For(user *models.User) *app.App
	// Forget drops the App of the user with ID user, whose account is gone.
	Forget(user int64)
}

// New builds the server build's services: one App per signed-in user, whose events go to that user's streams.
func New(env *config.Env, la *laravel.App) Services {
	hub := live.NewHub()
	guards := readGuards(env)
	ctx := la.Context(context.Background())
	vapid := readVAPID(env, config.From(ctx).App.URL)
	return Services{
		Live:    hub,
		Guards:  guards,
		WebPush: vapid,
		Workspaces: &perUser{
			ctx:      ctx,
			clientID: env.String("GITHUB_CLIENT_ID", ""),
			quotas:   guards.Quotas,
			hub:      hub,
			vapid:    vapid,
			prPoll:   guards.PRPoll,
			apps:     map[int64]*app.App{},
		},
	}
}

// Desktop builds the desktop window's services: every request is the window's App's.
func Desktop(a *app.App) func(*config.Env, *laravel.App) Services {
	return func(*config.Env, *laravel.App) Services {
		return Services{Workspaces: one{a}}
	}
}

// Embedded builds the services of `gitura embed`: the desktop's, with a's events going to its page's stream.
func Embedded(a *app.App, hub *live.Hub) func(*config.Env, *laravel.App) Services {
	return func(*config.Env, *laravel.App) Services {
		return Services{Workspaces: one{a}, Live: hub}
	}
}

// From returns the services of ctx's application.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

type one struct{ app *app.App }

// For returns the window's App, whoever the user.
func (o one) For(*models.User) *app.App { return o.app }

// Forget does nothing: the window's App lives as long as the window.
func (one) Forget(int64) {}

// perUser keeps one App per user, created on the user's first request.
// ponytail: Apps live until the process ends; evict idle ones if memory per user matters.
type perUser struct {
	ctx      context.Context
	clientID string
	quotas   app.Quotas
	hub      *live.Hub
	vapid    push.VAPID
	prPoll   time.Duration

	mu   sync.Mutex
	apps map[int64]*app.App
}

// For returns user's App, creating it on first use.
func (p *perUser) For(user *models.User) *app.App {
	p.mu.Lock()
	defer p.mu.Unlock()
	if a, ok := p.apps[user.ID]; ok {
		return a
	}
	id := user.ID
	a := app.ForUser(p.ctx, p.clientID, user, p.quotas, func(name string, data any) {
		p.hub.Publish(id, live.Event{Name: name, Data: data})
	})
	a.PRPoll = p.prPoll
	a.Listening = func() bool { return p.hub.Listening(id) }
	if p.vapid.Enabled() {
		a.Push = p.pusher(id)
	}
	p.apps[id] = a
	return a
}

// pushTimeout bounds one notice's delivery to all of a user's browsers.
const pushTimeout = 30 * time.Second

// pusher returns the App's Push for user, which sends in the background so the write behind a notice never
// waits on push services.
// ponytail: sent in-process and lost on restart; a Laravel queued job if delivery must survive restarts.
func (p *perUser) pusher(user int64) func(model.Notice) {
	return func(n model.Notice) {
		go func() {
			ctx, cancel := context.WithTimeout(p.ctx, pushTimeout)
			defer cancel()
			push.Send(ctx, p.vapid, user, n)
		}()
	}
}

// Forget drops user's App.
func (p *perUser) Forget(user int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.apps, user)
}
