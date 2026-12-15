package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// MaxPushEndpoint is the longest push endpoint push_subscriptions.endpoint holds.
const MaxPushEndpoint = 700

// PushSubscription is a browser's web push subscription, as PushSubscription.toJSON() gives it.
type PushSubscription struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Endpoint  string    `json:"endpoint"`
	P256dh    string    `json:"p256dh" db:"p256dh"`
	Auth      string    `json:"auth"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MaxPushSubscriptions is how many browsers one user keeps push on in; enrolling another drops the oldest, so
// one account can't grow the sends behind every notice.
const MaxPushSubscriptions = 10

// ErrPushEndpointTaken refuses a subscription whose endpoint another user enrolled.
var ErrPushEndpointTaken = errors.New("conflict: this browser is subscribed to another account's notifications")

// SavePushSubscription stores s for its user, or updates its keys if they already hold its endpoint. An
// endpoint never changes hands: ErrPushEndpointTaken if another user holds it.
func SavePushSubscription(ctx context.Context, s PushSubscription) error {
	held, created, err := model.FirstOrCreate[PushSubscription](ctx,
		db.Values{"endpoint": s.Endpoint}, db.Values{"user_id": s.UserID, "p256dh": s.P256dh, "auth": s.Auth})
	switch {
	case err != nil:
		return err
	case held.UserID != s.UserID:
		return ErrPushEndpointTaken
	case created:
		return pruneOldestPush(ctx, s.UserID)
	}
	_, err = model.Query[PushSubscription]().WhereEq("user_id", s.UserID).WhereEq("endpoint", s.Endpoint).
		Update(ctx, db.Values{"p256dh": s.P256dh, "auth": s.Auth})
	return err
}

// pruneOldestPush deletes user's subscriptions beyond the newest MaxPushSubscriptions.
func pruneOldestPush(ctx context.Context, user int64) error {
	ids, err := model.Query[PushSubscription]().WhereEq("user_id", user).OrderByDesc("id").Pluck[int64](ctx, "id")
	if err != nil || len(ids) <= MaxPushSubscriptions {
		return err
	}
	_, err = model.Query[PushSubscription]().WhereIn("id", ids[MaxPushSubscriptions:]).Delete(ctx)
	return err
}

// HasPushSubscription reports whether user holds the subscription at endpoint.
func HasPushSubscription(ctx context.Context, user int64, endpoint string) (bool, error) {
	return model.Query[PushSubscription]().WhereEq("user_id", user).WhereEq("endpoint", endpoint).Exists(ctx)
}

// PushSubscriptions returns user's subscriptions.
func PushSubscriptions(ctx context.Context, user int64) ([]PushSubscription, error) {
	return model.Query[PushSubscription]().WhereEq("user_id", user).OrderBy("id").Get(ctx)
}

// DeletePushSubscription deletes user's subscription at endpoint, if they have one.
func DeletePushSubscription(ctx context.Context, user int64, endpoint string) error {
	_, err := model.Query[PushSubscription]().WhereEq("user_id", user).WhereEq("endpoint", endpoint).Delete(ctx)
	return err
}

// DeletePushEndpoint deletes the subscription at endpoint, whoever's it is.
func DeletePushEndpoint(ctx context.Context, endpoint string) error {
	_, err := model.Query[PushSubscription]().WhereEq("endpoint", endpoint).Delete(ctx)
	return err
}
