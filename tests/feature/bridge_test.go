package feature_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/bootstrap"
	"app/internal/inbox"
	"app/internal/keyring"
	imodel "app/internal/model"
	"app/internal/remote"
	"app/models"
	"app/services"
)

// serveOverHTTP serves the server build on a real loopback port, as the bridge reaches it.
func serveOverHTTP(t *testing.T) (*httptest.Server, context.Context) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	vars := map[string]string{"APP_URL": "http://" + ln.Addr().String()}
	for k, v := range testEnvVars {
		vars[k] = v
	}
	opts := bootstrap.Options(fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, nil)
	opts.Env = config.NewEnv(vars)
	a, err := laravel.New(opts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = a.Close() })
	ctx := a.Context(context.Background())
	require.NoError(t, a.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force"))
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: a}}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, ctx
}

var testEnvVars = map[string]string{
	"APP_ENV":           "testing",
	"APP_KEY":           "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	"DATABASE_URL":      "sqlite::memory:",
	"CACHE_STORE":       "memory",
	"QUEUE_CONNECTION":  "sync",
	"SESSION_DRIVER":    "memory",
	"OTEL_SDK_DISABLED": "true",
}

// consentAs is the browser: user, signed in, allows the agent, or the desktop app, on the consent page.
func consentAs(ctx context.Context, user *models.User) func(string) error {
	return func(link string) error {
		u, err := url.Parse(link)
		if err != nil {
			return err
		}
		q := u.Query()
		scope := models.ScopeMCP + " " + models.ScopePRs
		if q.Get("scope") == models.ScopeApp {
			scope = models.ScopeApp + " " + models.ScopePRs
		}
		code, err := models.IssueOAuthCode(ctx, user.ID, q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge"), scope)
		if err != nil {
			return err
		}
		go func() {
			res, err := http.Get(q.Get("redirect_uri") + "?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(q.Get("state")))
			if err == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}
}

// connectBridge runs the bridge against srv, signed in as user, and returns the agent's session with it.
func connectBridge(t *testing.T, srv *httptest.Server, ctx context.Context, user *models.User) *mcp.ClientSession {
	return connectBridgeWith(t, srv, ctx, user, memKeyring{})
}

// connectBridgeWith is connectBridge keeping its sign-in in keys.
func connectBridgeWith(t *testing.T, srv *httptest.Server, ctx context.Context, user *models.User, keys keyring.Store) *mcp.ClientSession {
	t.Helper()
	consent := consentAs(ctx, user)
	runCtx, cancel := context.WithCancel(context.Background())
	agentIn, bridgeOut := io.Pipe()
	bridgeIn, agentOut := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := remote.Run(runCtx, context.Background(), srv.URL+"/mcp", bridgeIn, bridgeOut, keys, consent, 0, nil)
		_ = bridgeOut.CloseWithError(err)
		done <- err
	}()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil).Connect(runCtx, &mcp.IOTransport{Reader: agentIn, Writer: agentOut}, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = session.Close()
		cancel()
		<-done
	})
	return session
}

func TestRemoteRun_RealServer_SignsInAndPostsWithLocalHTML(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	session := connectBridge(t, srv, ctx, &alice)
	runCtx := context.Background()

	res, err := session.CallTool(runCtx, &mcp.CallToolParams{Name: "post_inbox_item", Arguments: map[string]any{"source": "Bridge", "title": "Hello"}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	n, err := model.Query[models.InboxItem]().WhereEq("user_id", alice.ID).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	path := filepath.Join(t.TempDir(), "tour.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"title":"From disk","stops":[{"id":"a","title":"A","pr":"o/r#1"}]}`), 0o600))
	res, err = session.CallTool(runCtx, &mcp.CallToolParams{Name: "start_review", Arguments: map[string]any{"tour_path": path}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	reviews, err := model.Query[models.GuideReview]().WhereEq("user_id", alice.ID).Get(ctx)
	require.NoError(t, err)
	require.Len(t, reviews, 1)
	assert.Equal(t, "From disk", reviews[0].Title)
}

func TestRemoteRun_ReplyCommand_KeptOnTheHostAndRunThereWhenTheUserResponds(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	session := connectBridge(t, srv, ctx, &alice)

	out := filepath.Join(t.TempDir(), "reply.txt")
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "post_inbox_item", Arguments: map[string]any{
		"source": "Bridge", "title": "Ship it?", "repo": "acme/api", "session": map[string]any{"app": "pi", "id": "s1"}, "actions": []map[string]any{{"id": "go", "label": "Go"}},
		"reply_command": map[string]any{"argv": []string{"sh", "-c", `cat > "$0"; echo ran here`, out}},
	}})
	require.NoError(t, err)
	require.False(t, res.IsError, res.Content)

	row, err := model.Query[models.InboxItem]().WhereEq("user_id", alice.ID).First(ctx)
	require.NoError(t, err)
	assert.Nil(t, row.ReplyCommand, "the argv never reaches the server")
	assert.Equal(t, "acme/api", row.Repo)
	require.NotNil(t, row.Session)
	assert.Equal(t, imodel.InboxSession{App: "pi", ID: "s1"}, row.Session.V)
	assert.NotEmpty(t, row.ReplyClient)
	assert.Contains(t, row.ReplyHost, "gitura mcp on ")

	a := services.From(ctx).Workspaces.For(&alice)
	it, err := a.RespondInboxItem(row.ID, "go", "")
	require.NoError(t, err)
	assert.Equal(t, inbox.StatusOpen, it.Status, "open until the host reports")

	require.Eventually(t, func() bool {
		it, err = a.GetInboxItem(row.ID)
		return err == nil && it.Status == inbox.StatusActioned
	}, 20*time.Second, 50*time.Millisecond)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(got), "Action: Go (go)")
	last := it.Events[len(it.Events)-1]
	assert.Equal(t, inbox.KindCommand, last.Kind)
	assert.Equal(t, "ran here", last.Output)
	n, err := model.Query[models.InboxReply]().Count(ctx)
	require.NoError(t, err)
	assert.Zero(t, n, "the bridge's report takes the reply off the queue")
}
