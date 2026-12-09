// Package services holds what gitura's handlers share across requests: each user's workspace and the live
// event hub.
package services

import (
	"context"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/app"
	"app/internal/live"
	"app/models"
)

// Services are the application's shared services.
type Services struct {
	// Workspaces finds the App that holds a user's data and loaded state.
	Workspaces Workspaces
	// Live delivers events to the server build's event streams; nil on the desktop, whose window gets Wails events.
	Live *live.Hub
}

// Workspaces finds the App serving a user.
type Workspaces interface {
	For(user *models.User) *app.App
}

// New builds the server build's services: one App per signed-in user, whose events go to that user's streams.
func New(env *config.Env, la *laravel.App) Services {
	hub := live.NewHub()
	return Services{
		Live: hub,
		Workspaces: &perUser{
			ctx:      la.Context(context.Background()),
			clientID: env.String("GITHUB_CLIENT_ID", ""),
			hub:      hub,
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

// From returns the services of ctx's application.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

type one struct{ app *app.App }

// For returns the window's App, whoever the user.
func (o one) For(*models.User) *app.App { return o.app }

// perUser keeps one App per user, created on the user's first request.
// ponytail: Apps live until the process ends; evict idle ones if memory per user matters.
type perUser struct {
	ctx      context.Context
	clientID string
	hub      *live.Hub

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
	a := app.ForUser(p.ctx, p.clientID, user, func(name string, data any) {
		p.hub.Publish(id, live.Event{Name: name, Data: data})
	})
	p.apps[id] = a
	return a
}
