package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

type memKeys struct {
	mu sync.Mutex
	m  map[string]string
}

func (k *memKeys) Set(svc, acct, pwd string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[svc+"/"+acct] = pwd
	return nil
}

func (k *memKeys) Get(svc, acct string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[svc+"/"+acct]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (k *memKeys) Delete(svc, acct string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, svc+"/"+acct)
	return nil
}

// fakeServer is a gitura server's MCP sign-in and /mcp, with set_visual recording the html it gets. A refresh
// rotates both tokens, as the server's does.
type fakeServer struct {
	*httptest.Server
	mu            sync.Mutex
	html          string
	approvals     int
	registrations int
	refreshes     int
	access        string
	refresh       string
	// showsCodes is a server new enough to show a code to paste.
	showsCodes bool
}

func newFakeServer(t *testing.T) *fakeServer {
	f := &fakeServer{access: "at", refresh: "rt"}
	mux := http.NewServeMux()
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(v))
	}
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"resource": f.URL + "/mcp", "authorization_servers": []string{f.URL}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"issuer": f.URL, "authorization_endpoint": f.URL + "/authorize", "token_endpoint": f.URL + "/token",
			"registration_endpoint": f.URL + "/register", "response_types_supported": []string{"code"},
			"code_challenge_methods_supported": []string{"S256"}, "gitura_pasted_code_supported": f.showsCodes,
		})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.registrations++
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]any{"client_id": "c1", "redirect_uris": []string{"http://127.0.0.1/callback"}})
	})
	// The user allows at once: the "browser" lands on the bridge's loopback redirect.
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.approvals++
		f.mu.Unlock()
		q := r.URL.Query()
		if q.Get("redirect_uri") == pastedRedirectURI {
			if q.Get("client_id") != "c1" {
				w.WriteHeader(http.StatusUnauthorized)
			}
			return
		}
		if q.Get("client_id") != "c1" {
			http.Redirect(w, r, q.Get("redirect_uri")+"?error=invalid_client&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
			return
		}
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=the-code&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		f.mu.Lock()
		defer f.mu.Unlock()
		code := r.Form.Get("code") == "the-code" && r.Form.Get("code_verifier") != ""
		refresh := r.Form.Get("grant_type") == "refresh_token" && r.Form.Get("refresh_token") == f.refresh
		if r.Form.Get("client_id") != "c1" || !code && !refresh {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		if refresh {
			f.refreshes++
			f.access, f.refresh = fmt.Sprintf("at%d", f.refreshes), fmt.Sprintf("rt%d", f.refreshes)
		}
		writeJSON(w, map[string]any{"access_token": f.access, "token_type": "Bearer", "expires_in": 3600, "refresh_token": f.refresh})
	})
	server := mcp.NewServer(&mcp.Implementation{Name: "gitura"}, &mcp.ServerOptions{Instructions: "be kind"})
	type visualIn struct {
		HTML     string `json:"html,omitempty"`
		HTMLPath string `json:"html_path,omitempty"`
	}
	mcp.AddTool(server, &mcp.Tool{Name: "set_visual"}, func(_ context.Context, _ *mcp.CallToolRequest, in visualIn) (*mcp.CallToolResult, struct{}, error) {
		if in.HTMLPath != "" {
			return nil, struct{}{}, errors.New("validation: html_path is not available")
		}
		f.mu.Lock()
		f.html = in.HTML
		f.mu.Unlock()
		return nil, struct{}{}, nil
	})
	verify := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if token != f.access {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Expiration: time.Now().Add(time.Hour)}, nil
	}
	stream := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true})
	mux.Handle("/mcp", auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: f.URL + "/.well-known/oauth-protected-resource/mcp",
	})(stream))
	return f
}

// openWith is a browser that follows the consent page's redirect to the bridge.
func openWith(t *testing.T) func(string) error {
	return func(link string) error {
		go func() {
			res, err := http.Get(link) // #nosec G107 -- the test server's own link.
			if err == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}
}

// runBridge starts the bridge and returns a client session talking to it over stdio pipes, and a stop that
// ends the bridge. A bridge left running keeps reading the shared sign-in, so end one run before a later one.
func runBridge(t *testing.T, f *fakeServer, keys *memKeys, open func(string) error) (*mcp.ClientSession, func()) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	agentIn, bridgeOut := io.Pipe()
	bridgeIn, agentOut := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := Run(ctx, context.Background(), f.URL+"/mcp", bridgeIn, bridgeOut, keys, open, 0, nil)
		// Ends the agent's wait for a bridge that failed to start.
		_ = bridgeOut.CloseWithError(err)
		done <- err
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: agentIn, Writer: agentOut}, nil)
	require.NoError(t, err)
	stop := sync.OnceFunc(func() {
		_ = session.Close()
		cancel()
		<-done
	})
	t.Cleanup(stop)
	return session, stop
}

func TestRun_FirstUse_SignsInInlinesHTMLPathAndSavesToken(t *testing.T) {
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{}}
	session, _ := runBridge(t, f, keys, openWith(t))
	assert.Equal(t, "be kind", session.InitializeResult().Instructions)

	path := filepath.Join(t.TempDir(), "v.html")
	require.NoError(t, os.WriteFile(path, []byte("<h1>local</h1>"), 0o600))
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "set_visual", Arguments: map[string]any{"html_path": path}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	f.mu.Lock()
	assert.Equal(t, "<h1>local</h1>", f.html)
	f.mu.Unlock()

	v, err := keys.Get("com.gitura.app", "mcp-sign-in:"+f.URL+"/mcp")
	require.NoError(t, err)
	assert.Contains(t, v, `"client_id":"c1"`)
}

func TestRun_SavedToken_NoBrowser(t *testing.T) {
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{}}
	_, stop := runBridge(t, f, keys, openWith(t))
	stop()
	require.Equal(t, 1, f.approvals)

	runBridge(t, f, keys, func(string) error { return errors.New("the browser must not open") })
	assert.Equal(t, 1, f.approvals)
}

func TestRun_TokenLost_SignsInAgainAsTheSameClient(t *testing.T) {
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{}}
	_, stop := runBridge(t, f, keys, openWith(t))
	stop()
	// The refresh token stops working, as when it expires or the user signs the bridge out in Settings.
	require.NoError(t, keys.Set("com.gitura.app", "mcp-sign-in:"+f.URL+"/mcp",
		`{"client_id":"c1","token_url":"`+f.URL+`/token","token":{"access_token":"old","refresh_token":"revoked","expiry":"2000-01-01T00:00:00Z"}}`))

	runBridge(t, f, keys, openWith(t))

	assert.Equal(t, 1, f.registrations)
	assert.Equal(t, 2, f.approvals)
}

func TestRun_ServerLostTheClient_RegistersAgain(t *testing.T) {
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{"com.gitura.app/mcp-sign-in:" + f.URL + "/mcp": `{"client_id":"gone","token_url":"` + f.URL + `/token"}`}}

	runBridge(t, f, keys, openWith(t))

	assert.Equal(t, 1, f.registrations)
	v, err := keys.Get("com.gitura.app", "mcp-sign-in:"+f.URL+"/mcp")
	require.NoError(t, err)
	assert.Contains(t, v, `"client_id":"c1"`)
}
