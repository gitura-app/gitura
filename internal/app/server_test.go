package app

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gokeyring "github.com/zalando/go-keyring"

	"app/internal/model"
	"app/internal/remote"
	"app/internal/settings"
)

type emitted struct {
	name string
	data any
}

func TestRelay_ServerEvents_EmitsKnownOnesWithTheirPayloads(t *testing.T) {
	a := New("")
	var got []emitted
	a.Emit = func(name string, data any) { got = append(got, emitted{name, data}) }

	a.relay(remote.Event{Name: "inbox:updated", Data: []byte(`{"item_id":"i1"}`)})
	a.relay(remote.Event{Name: "grill:open", Data: []byte("null")})
	a.relay(remote.Event{Name: "pr:load-progress", Data: []byte(`{}`)})
	a.relay(remote.Event{Name: "guide:updated", Data: []byte(`not json`)})

	assert.Equal(t, []emitted{{"inbox:updated", model.InboxUpdate{ItemID: "i1"}}, {"grill:open", nil}}, got)
}

func TestServerForward_NotFollowing_ReturnsNil(t *testing.T) {
	assert.Nil(t, ServerForward(New("")))
}

// mapKeys is an in-memory keyring.
type mapKeys map[string]string

func (k mapKeys) Set(svc, acct, pwd string) error { k[svc+acct] = pwd; return nil }
func (k mapKeys) Get(svc, acct string) (string, error) {
	if v, ok := k[svc+acct]; ok {
		return v, nil
	}
	return "", gokeyring.ErrNotFound
}
func (k mapKeys) Delete(svc, acct string) error { delete(k, svc+acct); return nil }

// newTestServer returns a link to a server that answers every request 404.
func newTestServer(t *testing.T) *remote.Server {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	s, err := remote.NewServer(srv.URL, mapKeys{}, nil, 0)
	require.NoError(t, err)
	return s
}

func TestConnect_LaterConnectFinishedFirst_KeepsTheLaterOne(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := New("")
	a.ctx = t.Context()
	a.Emit = func(string, any) {}
	older, later := newTestServer(t), newTestServer(t)
	genOlder := a.serverGen.Add(1)
	a.serverGen.Add(1)
	a.follow(later)

	_, err := a.connect(genOlder, older)
	assert.ErrorContains(t, err, "server: Didn’t connect")
	assert.Same(t, later, a.server())
}

func TestConnect_DisconnectedMeanwhile_StaysDisconnected(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New("")
	a.ctx = t.Context()
	a.Emit = func(string, any) {}
	gen := a.serverGen.Add(1)
	require.NoError(t, a.DisconnectServer())

	_, err := a.connect(gen, newTestServer(t))
	assert.ErrorContains(t, err, "server: Didn’t connect")
	assert.Nil(t, a.server())
}

func TestLinkServer_NotAGituraServer_LeavesSettingsAlone(t *testing.T) {
	isolateConfig(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	_, err := LinkServer(t.Context(), srv.URL, 0)
	assert.ErrorContains(t, err, "isn’t a gitura server")
	cfg, err := settings.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Server)
}

func TestUnlinkServer_FollowingNone_ReturnsEmpty(t *testing.T) {
	isolateConfig(t)

	got, err := UnlinkServer(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestUnlinkServer_FollowingOne_ClearsTheSetting(t *testing.T) {
	isolateConfig(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	gokeyring.MockInit()
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	_, err := settings.Update(func(cfg *settings.Config) error {
		cfg.Server = srv.URL
		return nil
	})
	require.NoError(t, err)

	got, err := UnlinkServer(t.Context())
	require.NoError(t, err)
	assert.Equal(t, srv.URL, got)
	cfg, err := settings.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Server)
}

func TestDisconnectServer_SettingNamesAnotherServer_KeepsIt(t *testing.T) {
	isolateConfig(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	gokeyring.MockInit()
	a := New("")
	a.ctx = t.Context()
	a.Emit = func(string, any) {}
	a.follow(newTestServer(t))
	_, err := settings.Update(func(cfg *settings.Config) error {
		cfg.Server = "https://other.example.com"
		return nil
	})
	require.NoError(t, err)

	require.NoError(t, a.DisconnectServer())
	cfg, err := settings.Load()
	require.NoError(t, err)
	assert.Equal(t, "https://other.example.com", cfg.Server)
	assert.Nil(t, a.server())
}

func TestDisconnectServer_SettingNamesTheFollowedServer_ClearsIt(t *testing.T) {
	isolateConfig(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	gokeyring.MockInit()
	a := New("")
	a.ctx = t.Context()
	a.Emit = func(string, any) {}
	s := newTestServer(t)
	a.follow(s)
	_, err := settings.Update(func(cfg *settings.Config) error {
		cfg.Server = s.URL()
		return nil
	})
	require.NoError(t, err)

	require.NoError(t, a.DisconnectServer())
	cfg, err := settings.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Server)
}

func TestDisconnectServer_SettingHasATrailingSlash_ClearsIt(t *testing.T) {
	isolateConfig(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	gokeyring.MockInit()
	a := New("")
	a.ctx = t.Context()
	a.Emit = func(string, any) {}
	s := newTestServer(t)
	a.follow(s)
	_, err := settings.Update(func(cfg *settings.Config) error {
		cfg.Server = s.URL() + "/"
		return nil
	})
	require.NoError(t, err)

	require.NoError(t, a.DisconnectServer())
	cfg, err := settings.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Server)
}

func TestUnlinkServer_NoStateDirectory_KeepsTheSetting(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("settings.toml follows HOME off Linux")
	}
	isolateConfig(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	_, err := settings.Update(func(cfg *settings.Config) error {
		cfg.Server = srv.URL
		return nil
	})
	require.NoError(t, err)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")

	_, err = UnlinkServer(t.Context())
	require.ErrorContains(t, err, "state directory")
	cfg, err := settings.Load()
	require.NoError(t, err)
	assert.Equal(t, srv.URL, cfg.Server)
}
