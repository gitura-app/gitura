package feature_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	imodel "app/internal/model"
	"app/internal/push"
	"app/models"
	"app/tests"
)

// browserKeys returns a subscription's keys as a browser makes them: an uncompressed P-256 public key and a
// 16-byte auth secret, base64url-encoded.
func browserKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	secret := make([]byte, 16)
	_, err = rand.Read(secret)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(secret)
}

func subscription(endpoint string) map[string]any {
	return map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": "BPkey", "auth": "secret"}}
}

func subscribe(t *testing.T, c *laraveltest.Client, user int64, endpoint string) {
	t.Helper()
	p256dh, auth := browserKeys(t)
	require.NoError(t, models.SavePushSubscription(c.Context(), models.PushSubscription{UserID: user, Endpoint: endpoint, P256dh: p256dh, Auth: auth}))
}

func TestPushConfig_KeysSet_ReturnsThePublicKey(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_VAPID_PUBLIC_KEY": "pub", "GITURA_VAPID_PRIVATE_KEY": "priv", "GITURA_VAPID_SUBJECT": "mailto:ops@example.com"})

	c.ActingAs(githubUser(t, c, 1, "alice")).GetJSON("/ui/push").AssertOK().AssertJSONPath("public_key", "pub")
}

func TestPushConfig_NoContact_ReturnsAnEmptyKey(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_VAPID_PUBLIC_KEY": "pub", "GITURA_VAPID_PRIVATE_KEY": "priv", "GITURA_VAPID_SUBJECT": "http://localhost"})

	c.ActingAs(githubUser(t, c, 1, "alice")).GetJSON("/ui/push").AssertOK().AssertJSONPath("public_key", "")
}

func TestPushConfig_PrivateKeyUnset_ReturnsAnEmptyKey(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_VAPID_PUBLIC_KEY": "pub"})

	c.ActingAs(githubUser(t, c, 1, "alice")).GetJSON("/ui/push").AssertOK().AssertJSONPath("public_key", "")
}

func TestPushConfig_Desktop_IsNotRouted(t *testing.T) {
	tests.NewDesktop(t).GetJSON("/ui/push").AssertNotFound()
}

func TestPushSubscriptions_SubscribeThenUnsubscribe_StoresThenDeletesTheRow(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	as := c.ActingAs(alice)
	endpoint := "https://push.example/send/abc"

	as.PostJSON("/ui/push/subscriptions", subscription(endpoint)).AssertNoContent()
	as.PostJSON("/ui/push/subscriptions", subscription(endpoint)).AssertNoContent()

	c.AssertDatabaseCount("push_subscriptions", 1)
	c.AssertDatabaseHas("push_subscriptions", db.Values{"user_id": alice.ID, "endpoint": endpoint, "p256dh": "BPkey", "auth": "secret"})

	as.DeleteJSON("/ui/push/subscriptions?endpoint=" + url.QueryEscape(endpoint)).AssertNoContent()

	c.AssertDatabaseMissing("push_subscriptions", db.Values{"endpoint": endpoint})
}

func TestPushSubscriptions_AnotherUsersEndpoint_IsRefused(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	endpoint := "https://push.example/send/abc"
	c.ActingAs(alice).PostJSON("/ui/push/subscriptions", subscription(endpoint)).AssertNoContent()

	body := map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": "BPbob", "auth": "bob"}}
	c.ActingAs(bob).PostJSON("/ui/push/subscriptions", body).AssertConflict()

	c.AssertDatabaseCount("push_subscriptions", 1)
	c.AssertDatabaseHas("push_subscriptions", db.Values{"user_id": alice.ID, "endpoint": endpoint, "p256dh": "BPkey", "auth": "secret"})
}

func TestPushSubscriptions_SameUserAgain_UpdatesTheKeys(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	as := c.ActingAs(alice)
	endpoint := "https://push.example/send/abc"
	as.PostJSON("/ui/push/subscriptions", subscription(endpoint)).AssertNoContent()

	as.PostJSON("/ui/push/subscriptions", map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": "BPnew", "auth": "new"}}).AssertNoContent()

	c.AssertDatabaseCount("push_subscriptions", 1)
	c.AssertDatabaseHas("push_subscriptions", db.Values{"user_id": alice.ID, "endpoint": endpoint, "p256dh": "BPnew", "auth": "new"})
}

func TestPushConfig_Endpoint_ReportsWhetherTheUserHoldsIt(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_VAPID_PUBLIC_KEY": "pub", "GITURA_VAPID_PRIVATE_KEY": "priv", "GITURA_VAPID_SUBJECT": "mailto:ops@example.com"})
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	endpoint := "https://push.example/send/abc"
	c.ActingAs(alice).PostJSON("/ui/push/subscriptions", subscription(endpoint)).AssertNoContent()
	path := func(e string) string { return "/ui/push?endpoint=" + url.QueryEscape(e) }

	c.ActingAs(alice).GetJSON(path(endpoint)).AssertOK().AssertJSONPath("public_key", "pub").AssertJSONPath("subscribed", true)
	c.ActingAs(bob).GetJSON(path(endpoint)).AssertOK().AssertJSONPath("subscribed", false)
	c.ActingAs(alice).GetJSON(path("https://push.example/send/other")).AssertOK().AssertJSONPath("subscribed", false)
	c.ActingAs(alice).GetJSON("/ui/push").AssertOK().AssertJSONPath("subscribed", false)
}

func TestPushSubscriptions_AnotherUsersEndpoint_IsNotDeleted(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	endpoint := "https://push.example/send/abc"
	c.ActingAs(alice).PostJSON("/ui/push/subscriptions", subscription(endpoint)).AssertNoContent()

	c.ActingAs(bob).DeleteJSON("/ui/push/subscriptions?endpoint=" + url.QueryEscape(endpoint)).AssertNoContent()

	c.AssertDatabaseHas("push_subscriptions", db.Values{"user_id": alice.ID, "endpoint": endpoint})
}

func TestPushSubscriptions_InvalidBody_IsRejected(t *testing.T) {
	c := tests.New(t)
	as := c.ActingAs(githubUser(t, c, 1, "alice"))

	for name, body := range map[string]any{
		"http endpoint": subscription("http://push.example/send/abc"),
		"no endpoint":   subscription(""),
		"no keys":       map[string]any{"endpoint": "https://push.example/send/abc"},
	} {
		t.Run(name, func(t *testing.T) {
			as.PostJSON("/ui/push/subscriptions", body).AssertUnprocessable()
		})
	}
	c.AssertDatabaseCount("push_subscriptions", 0)
}

func TestPushSubscriptions_Guest_IsUnauthorized(t *testing.T) {
	tests.New(t).PostJSON("/ui/push/subscriptions", subscription("https://push.example/send/abc")).AssertUnauthorized()
}

// pushService records the pushes it receives and answers each endpoint path with its status.
type pushService struct {
	mu       sync.Mutex
	statuses map[string]int
	got      map[string]http.Header
}

func (p *pushService) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.got[r.URL.Path] = r.Header
		w.WriteHeader(p.statuses[r.URL.Path])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPushSend_GoneEndpoint_DeletesItsSubscription(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	service := &pushService{statuses: map[string]int{"/gone": http.StatusGone, "/live": http.StatusCreated}, got: map[string]http.Header{}}
	srv := service.serve(t)
	subscribe(t, c, alice.ID, srv.URL+"/gone")
	subscribe(t, c, alice.ID, srv.URL+"/live")
	private, public, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)

	push.Send(c.Context(), push.VAPID{PublicKey: public, PrivateKey: private, Subject: "mailto:ops@example.com", HTTPClient: srv.Client()},
		alice.ID, imodel.Notice{Kind: imodel.NoticeInbox, Title: "Approve deploy", ID: "it-1"})

	require.Contains(t, service.got, "/live")
	assert.Equal(t, "86400", service.got["/live"].Get("TTL"))
	assert.Equal(t, "normal", service.got["/live"].Get("Urgency"))
	assert.Contains(t, service.got["/live"].Get("Authorization"), "vapid ")
	c.AssertDatabaseMissing("push_subscriptions", db.Values{"endpoint": srv.URL + "/gone"})
	c.AssertDatabaseHas("push_subscriptions", db.Values{"endpoint": srv.URL + "/live"})
}

func TestPushSend_LoopbackEndpoint_IsRefused(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	service := &pushService{statuses: map[string]int{"/gone": http.StatusGone}, got: map[string]http.Header{}}
	srv := service.serve(t)
	subscribe(t, c, alice.ID, srv.URL+"/gone")
	private, public, err := webpush.GenerateVAPIDKeys()
	require.NoError(t, err)

	push.Send(c.Context(), push.VAPID{PublicKey: public, PrivateKey: private, Subject: "mailto:ops@example.com"}, alice.ID,
		imodel.Notice{Kind: imodel.NoticeInbox, Title: "Approve deploy", ID: "it-1"})

	service.mu.Lock()
	defer service.mu.Unlock()
	assert.Empty(t, service.got)
	c.AssertDatabaseHas("push_subscriptions", db.Values{"endpoint": srv.URL + "/gone"})
}

func TestPushSubscribe_PastTheCap_DropsTheOldest(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	for i := range models.MaxPushSubscriptions + 1 {
		subscribe(t, c, alice.ID, fmt.Sprintf("https://push.example.com/%d", i))
	}

	c.AssertDatabaseCount("push_subscriptions", models.MaxPushSubscriptions)
	c.AssertDatabaseMissing("push_subscriptions", db.Values{"endpoint": "https://push.example.com/0"})
	c.AssertDatabaseHas("push_subscriptions", db.Values{"endpoint": fmt.Sprintf("https://push.example.com/%d", models.MaxPushSubscriptions)})
}
