// Package push sends the server build's notices to its users' browsers as web push.
package push

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/SherClockHolmes/webpush-go"

	"app/internal/logger"
	"app/internal/model"
	"app/models"
)

// ttl is how long, in seconds, a push service keeps a notice for a browser that is offline.
const ttl = 24 * 60 * 60

// VAPID is the key pair that signs pushes, and the contact push services ask for.
type VAPID struct {
	PublicKey  string
	PrivateKey string
	// Subject is a mailto: or https: URL.
	Subject string
}

// Enabled reports whether both keys are set.
func (v VAPID) Enabled() bool {
	contact := strings.HasPrefix(v.Subject, "mailto:") || strings.HasPrefix(v.Subject, "https://")
	return v.PublicKey != "" && v.PrivateKey != "" && contact
}

// Send pushes n to each of user's browsers, dropping subscriptions their push service says are gone, and logs
// what fails.
func Send(ctx context.Context, v VAPID, user int64, n model.Notice) {
	subs, err := models.PushSubscriptions(ctx, user)
	if err != nil {
		logger.L.Warn("push: list subscriptions", "user", user, "err", err)
		return
	}
	if len(subs) == 0 {
		return
	}
	payload, err := json.Marshal(n)
	if err != nil {
		logger.L.Warn("push: encode the notice", "err", err)
		return
	}
	for _, s := range subs {
		if err := send(ctx, v, s, payload); err != nil {
			logger.L.Warn("push: send", "user", user, "err", err)
		}
	}
}

// send pushes payload to s, deleting s when its push service answers 404 or 410.
func send(ctx context.Context, v VAPID, s models.PushSubscription, payload []byte) error {
	res, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: s.Endpoint,
		Keys:     webpush.Keys{P256dh: s.P256dh, Auth: s.Auth},
	}, &webpush.Options{
		Subscriber:      v.Subject,
		VAPIDPublicKey:  v.PublicKey,
		VAPIDPrivateKey: v.PrivateKey,
		TTL:             ttl,
		Urgency:         webpush.UrgencyNormal,
	})
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return models.DeletePushEndpoint(ctx, s.Endpoint)
	case res.StatusCode >= http.StatusBadRequest:
		return fmt.Errorf("push service answered %s", res.Status)
	}
	return nil
}
