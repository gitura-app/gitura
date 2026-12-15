// Package push sends the server build's notices to its users' browsers as web push.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"time"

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
	// HTTPClient sends the pushes; nil sends through the client that only reaches public addresses. Tests set it
	// to reach httptest.
	HTTPClient *http.Client
}

// guarded sends pushes to subscriber-chosen endpoints. It dials only public addresses, so an endpoint can't
// reach the server's own network, and follows no redirect, which could lead there or carry the VAPID token
// over plain HTTP.
var guarded = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, Control: dialPublic}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   true,
	},
}

// internal holds the ranges netip's predicates miss that IANA's special-purpose registries mark not globally
// reachable, or that carry an IPv4 address a translator could route inward.
var internal = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("100:0:0:1::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("5f00::/16"),
}

// dialPublic refuses to connect to an address that isn't public. It runs on the resolved address, after DNS.
func dialPublic(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !public(ap.Addr()) {
		return fmt.Errorf("push: refusing to dial non-public address %s", ap.Addr())
	}
	return nil
}

// public reports whether ip is a public unicast address.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range internal {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Enabled reports whether both keys are set.
func (v VAPID) Enabled() bool {
	contact := strings.HasPrefix(v.Subject, "mailto:") || strings.HasPrefix(v.Subject, "https://")
	return v.PublicKey != "" && v.PrivateKey != "" && contact
}

// Send pushes n to each of user's browsers at once, dropping subscriptions their push service says are gone, and logs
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
	var wg sync.WaitGroup
	for _, s := range subs {
		wg.Go(func() {
			if err := send(ctx, v, s, payload); err != nil {
				logger.L.Warn("push: send", "user", user, "err", err)
			}
		})
	}
	wg.Wait()
}

// send pushes payload to s, deleting s when its push service answers 404 or 410.
func send(ctx context.Context, v VAPID, s models.PushSubscription, payload []byte) error {
	client := v.HTTPClient
	if client == nil {
		client = guarded
	}
	// webpush pads the message by appending to it, so each concurrent send needs its own copy.
	res, err := webpush.SendNotificationWithContext(ctx, bytes.Clone(payload), &webpush.Subscription{
		Endpoint: s.Endpoint,
		Keys:     webpush.Keys{P256dh: s.P256dh, Auth: s.Auth},
	}, &webpush.Options{
		Subscriber:      v.Subject,
		VAPIDPublicKey:  v.PublicKey,
		VAPIDPrivateKey: v.PrivateKey,
		TTL:             ttl,
		Urgency:         webpush.UrgencyNormal,
		HTTPClient:      client,
	})
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return models.DeletePushEndpoint(ctx, s.Endpoint)
	case res.StatusCode >= http.StatusMultipleChoices:
		// Redirects aren't followed, so one is a failed send too.
		return fmt.Errorf("push service answered %s", res.Status)
	}
	return nil
}
