// Package push lets the server build's browser tabs subscribe to web push.
package push

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/ui"
	"app/models"
	"app/services"
)

// Config tells the frontend the key to subscribe with, an empty key meaning web push is off, and whether the
// asked-about endpoint is the signed-in user's.
type Config struct {
	PublicKey  string `json:"public_key"`
	Subscribed bool   `json:"subscribed"`
}

// ShowQuery optionally names the browser's current endpoint.
type ShowQuery struct {
	Endpoint string `json:"endpoint"`
}

// Rules cap the endpoint at what a subscription holds.
func (q *ShowQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Endpoint, rule.Max(models.MaxPushEndpoint)))
}

// Show returns the server's VAPID public key and whether the signed-in user holds the endpoint.
func Show(r *web.Request) *web.Response {
	in, err := r.Query[ShowQuery]()
	if err != nil {
		return web.Fail(err)
	}
	v := services.From(r).WebPush
	if !v.Enabled() {
		return web.JSON(Config{})
	}
	cfg := Config{PublicKey: v.PublicKey}
	if in.Endpoint != "" {
		cfg.Subscribed, err = models.HasPushSubscription(r, r.User[models.User]().ID, in.Endpoint)
	}
	return ui.Reply(cfg, err)
}

// Subscription is a browser's PushSubscription.toJSON().
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     Keys   `json:"keys"`
}

// Keys are a subscription's encryption keys.
type Keys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// Rules require an https endpoint and both keys.
func (s *Subscription) Rules() validation.Rules {
	return validation.For(s,
		rule.Field(&s.Endpoint, rule.Required, rule.URLSchemes("https"), rule.Max(models.MaxPushEndpoint)),
	)
}

// Rules require both keys.
func (k *Keys) Rules() validation.Rules {
	return validation.For(k,
		rule.Field(&k.P256dh, rule.Required, rule.Max(255)),
		rule.Field(&k.Auth, rule.Required, rule.Max(255)),
	)
}

// Store saves the browser's subscription for the signed-in user.
func Store(r *web.Request) *web.Response {
	in, err := r.Validate[Subscription]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(models.SavePushSubscription(r, models.PushSubscription{
		UserID: r.User[models.User]().ID, Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth,
	}))
}

// Endpoint names the subscription to delete.
type Endpoint struct {
	Endpoint string `json:"endpoint"`
}

// Rules require the endpoint.
func (e *Endpoint) Rules() validation.Rules {
	return validation.For(e, rule.Field(&e.Endpoint, rule.Required))
}

// Destroy deletes the signed-in user's subscription at the endpoint.
func Destroy(r *web.Request) *web.Response {
	in, err := r.Query[Endpoint]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Done(models.DeletePushSubscription(r, r.User[models.User]().ID, in.Endpoint))
}
