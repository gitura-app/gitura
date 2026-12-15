package models

import (
	"context"
	"time"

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

// SavePushSubscription stores s for its user, taking its endpoint over from whoever held it: a browser signed
// in as someone else keeps the same endpoint.
func SavePushSubscription(ctx context.Context, s PushSubscription) error {
	_, err := model.Upsert(ctx, []PushSubscription{s}, []string{"endpoint"}, "user_id", "p256dh", "auth")
	return err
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
