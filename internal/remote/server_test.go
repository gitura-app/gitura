package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// appKeys returns keys holding a sign-in to srv's /api with access token access, valid for an hour.
func appKeys(t *testing.T, srv *httptest.Server, access string) *memKeys {
	t.Helper()
	b, err := json.Marshal(map[string]any{"client_id": "c1", "token_url": srv.URL + "/oauth/token", "token": map[string]any{
		"access_token": access, "token_type": "Bearer", "refresh_token": "rt", "expiry": time.Now().Add(time.Hour).Format(time.RFC3339),
	}})
	require.NoError(t, err)
	return &memKeys{m: map[string]string{"com.gitura.app/mcp-sign-in:" + srv.URL + "/api": string(b)}}
}

func TestServerURL_PathAndSpaces_KeepsSchemeAndHost(t *testing.T) {
	got, err := ServerURL("  https://gitura.example.com/inbox?x=1 ")
	require.NoError(t, err)
	assert.Equal(t, "https://gitura.example.com", got)
	for _, ok := range []string{"http://localhost:8000", "http://127.0.0.1:8000", "http://[::1]:8000"} {
		_, err := ServerURL(ok)
		assert.NoError(t, err, ok)
	}
	for _, bad := range []string{"", "gitura.example.com", "ftp://gitura.example.com", "https://", "http://gitura.example.com", "http://10.0.0.2"} {
		_, err := ServerURL(bad)
		assert.ErrorContains(t, err, "validation:", bad)
	}
}

func TestServerHandler_SignedIn_ForwardsUIRouteToAPIWithToken(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/guides/g%201", r.URL.EscapedPath())
		assert.Equal(t, "with_results=true", r.URL.RawQuery)
		assert.Equal(t, "Bearer at", r.Header.Get("Authorization"))
		assert.Empty(t, r.Header.Get("Cookie"))
		_, _ = fmt.Fprint(w, `{"id":"g 1"}`)
	}))
	t.Cleanup(srv.Close)
	s, err := NewServer(srv.URL, appKeys(t, srv, "at"), nil, 0)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/ui/guides/g%201?with_results=true", nil)
	req.Header.Set("Cookie", "session=1")
	rec := httptest.NewRecorder()
	s.Handler("/ui").ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"id":"g 1"}`, rec.Body.String())
}

func TestServerHandler_NoSignIn_AsksToSignInAgain(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the server must not be called without a sign-in")
	}))
	t.Cleanup(srv.Close)
	s, err := NewServer(srv.URL, &memKeys{m: map[string]string{}}, nil, 0)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	s.Handler("/ui").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/inbox/items", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "server: Sign in to "+srv.URL+" again in Settings.")
	in, err := s.SignedIn()
	require.NoError(t, err)
	assert.False(t, in)
}

func TestServerCall_ServerError_KeepsItsMessage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"notfound: no such review"}`)
	}))
	t.Cleanup(srv.Close)
	s, err := NewServer(srv.URL, appKeys(t, srv, "at"), nil, 0)
	require.NoError(t, err)

	err = s.Call(context.Background(), http.MethodGet, "/guides/x", nil, nil)
	assert.EqualError(t, err, "notfound: no such review")
}

func TestServerCall_RedirectToAnotherHost_KeepsTokenHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("the redirect reached another host, with %q", r.Header.Get("Authorization"))
	}))
	t.Cleanup(other.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	s, err := NewServer(srv.URL, appKeys(t, srv, "at"), nil, 0)
	require.NoError(t, err)

	err = s.Call(context.Background(), http.MethodGet, "/guides/x", nil, nil)
	assert.ErrorContains(t, err, "refused a redirect")
}

func TestServerFollow_Stream_RelaysEventsAndReportsEachConnection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/events", r.URL.Path)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, ": keep-alive\n\nevent: inbox:updated\ndata: {\"item_id\":\"i1\"}\n\nevent: guide:open\ndata: null\n\n")
	}))
	t.Cleanup(srv.Close)
	s, err := NewServer(srv.URL, appKeys(t, srv, "at"), nil, 0)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connections := make(chan struct{}, 10)
	events := make(chan Event, 10)
	go s.Follow(ctx, func() { connections <- struct{}{} }, func(e Event) { events <- e })

	<-connections
	assert.Equal(t, Event{Name: "inbox:updated", Data: []byte(`{"item_id":"i1"}`)}, <-events)
	assert.Equal(t, Event{Name: "guide:open", Data: []byte("null")}, <-events)
	select {
	case <-connections:
	case <-time.After(5 * time.Second):
		t.Fatal("Follow did not reconnect after the stream ended")
	}
}

func TestReadEvents_MultilineData_JoinsLines(t *testing.T) {
	var got []Event
	err := readEvents(strings.NewReader("event: a\ndata: one\ndata: two\n\nevent: b\n"), func(e Event) { got = append(got, e) })
	require.NoError(t, err)
	assert.Equal(t, []Event{{Name: "a", Data: []byte("one\ntwo")}}, got, "an event the stream cuts off before its blank line is dropped")
}

func TestNewServer_CallbackPortOutOfRange_Fails(t *testing.T) {
	_, err := NewServer("https://gitura.example.com", &memKeys{m: map[string]string{}}, nil, 70000)
	assert.ErrorContains(t, err, "--callback-port 70000 is not a port")
}

func TestSignOut_FromAnotherInstance_ForgetsTheSignIn(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	keys := appKeys(t, srv, "at")
	app, err := NewServer(srv.URL, keys, nil, 0)
	require.NoError(t, err)
	cli, err := NewServer(srv.URL, keys, nil, 0)
	require.NoError(t, err)

	require.Error(t, cli.SignOut(t.Context()), "revoking fails on a 404 server, after the local sign-out")
	in, err := app.SignedIn()
	require.NoError(t, err)
	assert.False(t, in)
}
