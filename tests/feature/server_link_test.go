package feature_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/model"

	"app/internal/inbox"
	"app/internal/keyring"
	imodel "app/internal/model"
	"app/internal/remote"
	"app/models"
)

func TestServerLink_RealServer_SignsInForwardsAndSignsOut(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	it, _, err := inbox.NewStore(alice.ID).Post(ctx, imodel.InboxPost{Source: "Nightly", Title: "Approve deploy"})
	require.NoError(t, err)
	bg := context.Background()

	s, err := remote.NewServer(srv.URL+"/some/page", memKeyring{}, consentAs(ctx, &alice), 0)
	require.NoError(t, err)
	assert.Equal(t, srv.URL, s.URL())
	require.NoError(t, s.SignIn(bg))
	in, err := s.SignedIn()
	require.NoError(t, err)
	assert.True(t, in)
	tokens, err := model.Query[models.OAuthToken]().WhereEq("user_id", alice.ID).Get(ctx)
	require.NoError(t, err)
	require.Len(t, tokens, 1)
	assert.True(t, models.HasScope(tokens[0].Scope, models.ScopeApp))

	require.NoError(t, s.Call(bg, http.MethodGet, "/inbox/count", nil, nil), "ConnectServer's check that the server serves desktop apps")
	var items []imodel.InboxItem
	require.NoError(t, s.Call(bg, http.MethodGet, "/inbox/items", nil, &items))
	require.Len(t, items, 1)
	assert.Equal(t, it.ID, items[0].ID)

	rec := httptest.NewRecorder()
	s.Handler("/ui").ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ui/inbox/items/"+it.ID+"/dismiss", nil))
	assert.Less(t, rec.Code, 300, rec.Body.String())
	got, err := inbox.NewStore(alice.ID).Get(ctx, it.ID)
	require.NoError(t, err)
	assert.Equal(t, "done", got.Status)

	require.NoError(t, s.SignOut(bg))
	n, err := model.Query[models.OAuthToken]().WhereEq("user_id", alice.ID).Count(ctx)
	require.NoError(t, err)
	assert.Zero(t, n, "signing out revokes the sign-in on the server")
	err = s.Call(bg, http.MethodGet, "/inbox/items", nil, &items)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Sign in to "+srv.URL+" again")
}

func TestServerLink_RevokedOnServer_SignedInTurnsFalse(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	bg := context.Background()
	s, err := remote.NewServer(srv.URL, memKeyring{}, consentAs(ctx, &alice), 0)
	require.NoError(t, err)
	require.NoError(t, s.SignIn(bg))
	_, err = model.Query[models.OAuthToken]().WhereEq("user_id", alice.ID).Delete(ctx)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	s.Handler("/ui").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/inbox/items", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "again in Settings")
	var items []imodel.InboxItem
	require.Error(t, s.Call(bg, http.MethodGet, "/inbox/items", nil, &items))
	in, err := s.SignedIn()
	require.NoError(t, err)
	assert.False(t, in, "the refresh the refused token leads to finds the sign-in gone")
}

func TestServerLink_SignInBridge_BridgeStartsSignedInAndSignsOut(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	bg := context.Background()
	s, err := remote.NewServer(srv.URL, memKeyring{}, consentAs(ctx, &alice), 0)
	require.NoError(t, err)
	require.NoError(t, s.SignIn(bg))
	bridgeKeys := memKeyring{}

	require.NoError(t, s.SignInBridge(bg, bridgeKeys))
	require.NoError(t, s.SignInBridge(bg, bridgeKeys), "a bridge already signed in keeps its sign-in")
	mcpTokens, err := model.Query[models.OAuthToken]().WhereEq("user_id", alice.ID).WhereEq("scope", models.ScopeMCP+" "+models.ScopePRs).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, mcpTokens)

	box := remote.NewInbox(s.BridgeEndpoint(), bridgeKeys)
	_, err = box.PostItem(bg, imodel.InboxPost{Source: "Nightly", Title: "Approve deploy"})
	require.NoError(t, err, "the bridge posts without a browser")
	require.NoError(t, box.Close())

	require.NoError(t, s.SignOutBridge(bg, bridgeKeys))
	mcpTokens, err = model.Query[models.OAuthToken]().WhereEq("user_id", alice.ID).WhereEq("scope", models.ScopeMCP+" "+models.ScopePRs).Count(ctx)
	require.NoError(t, err)
	assert.Zero(t, mcpTokens, "signing the bridge out revokes it on the server")
	kept, err := keyring.ServerSignIn(bridgeKeys, s.BridgeEndpoint())
	require.NoError(t, err)
	assert.Contains(t, kept, `"client_id"`, "the bridge keeps its client, which queued replies go to")
	box = remote.NewInbox(s.BridgeEndpoint(), bridgeKeys)
	_, err = box.ListItems(bg, inbox.ListFilter{})
	require.Error(t, err)
	require.NoError(t, box.Close())
}

func TestServerLink_SignInBridgeWithLostClient_RegistersAgain(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	bg := context.Background()
	s, err := remote.NewServer(srv.URL, memKeyring{}, consentAs(ctx, &alice), 0)
	require.NoError(t, err)
	require.NoError(t, s.SignIn(bg))
	bridgeKeys := memKeyring{}
	require.NoError(t, keyring.SaveServerSignIn(bridgeKeys, s.BridgeEndpoint(), `{"client_id":"lost","token_url":"`+srv.URL+`/oauth/token"}`))

	require.NoError(t, s.SignInBridge(bg, bridgeKeys))
	kept, err := keyring.ServerSignIn(bridgeKeys, s.BridgeEndpoint())
	require.NoError(t, err)
	assert.NotContains(t, kept, `"lost"`)
	assert.Contains(t, kept, `"access_token"`)
}

// pastingUser allows the sign-in whose link it is shown and pastes the code into the terminal's input w.
type pastingUser struct {
	ctx  context.Context
	user *models.User
	w    io.Writer
}

func (p pastingUser) Write(b []byte) (int, error) {
	link := regexp.MustCompile(`http\S+`).FindString(string(b))
	u, err := url.Parse(link)
	if err != nil || link == "" {
		return 0, fmt.Errorf("no link in %q: %w", b, err)
	}
	q := u.Query()
	code, err := models.IssueOAuthCode(p.ctx, p.user.ID, q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge"), q.Get("scope"))
	if err != nil {
		return 0, err
	}
	go func() { _, _ = io.WriteString(p.w, code+"\n") }()
	return len(b), nil
}

func TestServerLink_PastedCode_SignsInWithoutABrowser(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	s, err := remote.NewServer(srv.URL, memKeyring{}, func(string) error { return errors.New("the browser must not open") }, 0)
	require.NoError(t, err)
	in, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close() })
	s.UsePaste(&remote.Paste{In: in, Out: pastingUser{ctx: ctx, user: &alice, w: w}, Required: true})

	require.NoError(t, s.SignIn(t.Context()))
	require.NoError(t, s.Call(t.Context(), http.MethodGet, "/inbox/count", nil, nil))
}
