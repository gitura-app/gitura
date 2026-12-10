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

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/bootstrap"
	"app/internal/remote"
	"app/models"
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

func TestRemoteRun_RealServer_SignsInAndPostsWithLocalHTML(t *testing.T) {
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))

	// The browser: alice, signed in, allows the agent on the consent page.
	consent := func(link string) error {
		u, err := url.Parse(link)
		if err != nil {
			return err
		}
		q := u.Query()
		code, err := models.IssueOAuthCode(ctx, alice.ID, q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge"))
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

	runCtx, cancel := context.WithCancel(context.Background())
	agentIn, bridgeOut := io.Pipe()
	bridgeIn, agentOut := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := remote.Run(runCtx, srv.URL+"/mcp", bridgeIn, bridgeOut, memKeyring{}, consent)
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
