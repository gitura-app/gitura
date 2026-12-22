package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"app/internal/inbox"
)

func signInKey(f *fakeServer) string { return "com.gitura.app/mcp-sign-in:" + f.URL + "/mcp" }

func savedSignIn(t *testing.T, f *fakeServer, access, refresh, expiry string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"client_id": "c1", "token_url": f.URL + "/token", "token": map[string]any{
		"access_token": access, "token_type": "Bearer", "refresh_token": refresh, "expiry": expiry,
	}})
	require.NoError(t, err)
	return string(b)
}

func TestInbox_NoSignIn_PointsAtLoginWithoutCallingTheServer(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	f.Close()

	_, err := NewInbox(f.URL+"/mcp", &memKeys{m: map[string]string{}}).ListItems(context.Background(), inbox.ListFilter{})

	require.ErrorContains(t, err, "not signed in to "+f.URL+"/mcp: sign in once with `gitura mcp login --server "+f.URL+"/mcp`")
}

func TestInbox_RevokedSignIn_PointsAtLoginWithoutABrowser(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{signInKey(f): savedSignIn(t, f, "old", "revoked", "2000-01-01T00:00:00Z")}}

	_, err := NewInbox(f.URL+"/mcp", keys).ListItems(context.Background(), inbox.ListFilter{})

	require.ErrorContains(t, err, "sign in once with `gitura mcp login --server")
	assert.Zero(t, f.approvals)
	assert.Contains(t, keys.m[signInKey(f)], `"client_id":"c1"`, "the next sign-in reuses the client")
}

func TestInbox_StoredSignIn_ConnectsAsTheBridgesClient(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{signInKey(f): savedSignIn(t, f, "at", "rt", "2999-01-01T00:00:00Z")}}
	ib := NewInbox(f.URL+"/mcp", keys)
	t.Cleanup(func() { _ = ib.Close() })

	// The fake server has no inbox tools: reaching the tool call proves the sign-in worked.
	_, err := ib.ListItems(context.Background(), inbox.ListFilter{})

	require.ErrorContains(t, err, "list_inbox_items")
	assert.NotContains(t, err.Error(), "not signed in")
	assert.Zero(t, f.approvals)
	assert.Zero(t, f.refreshes)
}

func TestSignIn_RefreshedByAnotherProcess_UsesItsToken(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{signInKey(f): savedSignIn(t, f, "at", "rt", "2000-01-01T00:00:00Z")}}
	bridge, err := newSignIn(f.URL+"/mcp", keys, nil, http.DefaultClient, 0)
	require.NoError(t, err)
	cli, err := newSignIn(f.URL+"/mcp", keys, nil, http.DefaultClient, 0)
	require.NoError(t, err)

	tok, err := cli.accessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "at1", tok)

	tok, err = bridge.accessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "at1", tok, "the bridge reads the rotated token instead of refreshing its stale copy")
	assert.Equal(t, 1, f.refreshes)
	assert.Contains(t, keys.m[signInKey(f)], `"refresh_token":"rt1"`)

	req, err := http.NewRequest(http.MethodPost, f.URL+"/mcp", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer at")
	newer, err := bridge.refreshedElsewhere(req)
	require.NoError(t, err)
	assert.True(t, newer, "a 401 for a token rotated meanwhile only needs a retry")
}

func TestSignIn_RefreshFailsOnTheNetwork_KeepsTheSignIn(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{signInKey(f): savedSignIn(t, f, "at", "rt", "2000-01-01T00:00:00Z")}}
	s, err := newSignIn(f.URL+"/mcp", keys, nil, http.DefaultClient, 0)
	require.NoError(t, err)
	f.Close()

	_, err = s.TokenSource(context.Background())

	require.Error(t, err)
	var sv saved
	require.NoError(t, json.Unmarshal([]byte(keys.m[signInKey(f)]), &sv))
	assert.Equal(t, &oauth2.Token{AccessToken: "at", TokenType: "Bearer", RefreshToken: "rt", Expiry: sv.Token.Expiry}, sv.Token)
}
