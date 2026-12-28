package remote

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"app/internal/filelock"
	"app/internal/keyring"
)

// signInWait is how long the bridge waits for the user to finish signing in in the browser.
const signInWait = 5 * time.Minute

// callbackPath is the loopback redirect URI's path; the server accepts any port for it (RFC 8252).
const callbackPath = "/callback"

// errInvalidClient is the server not knowing the saved client, after its database was reset.
var errInvalidClient = errors.New("sign-in: the server doesn't know this bridge's client")

// ErrSignInNeeded is a server there is no usable sign-in to, for a caller that can't open a browser.
var ErrSignInNeeded = errors.New("not signed in")

// saved is the sign-in kept in the keyring: enough to refresh the token in a later run. ClientID outlives a
// lost token, so the bridge signs in again as the same client, which the server queues inbox replies for.
type saved struct {
	ClientID string        `json:"client_id"`
	TokenURL string        `json:"token_url"`
	Token    *oauth2.Token `json:"token"`
}

// signIn is the bridge's [auth.OAuthHandler]: it runs MCP sign-in in the browser when the server answers 401,
// and refreshes and saves the token in the keyring.
type signIn struct {
	endpoint string
	keys     keyring.Store
	open     func(url string) error
	http     *http.Client
	// port is the loopback port the browser comes back to; 0 picks a free one.
	port int
	// paste has the user paste a code instead of the browser coming back to port; nil doesn't.
	paste *Paste
	// scope is the scope sign-in asks for: "" for an agent's, appScope for the desktop app's.
	scope string
	// name is what the server shows the user for this client, after this machine's host name.
	name string

	mu    sync.Mutex
	saved *saved
}

func newSignIn(endpoint string, keys keyring.Store, open func(string) error, client *http.Client, port int) (*signIn, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("--callback-port %d is not a port", port)
	}
	s := &signIn{endpoint: endpoint, keys: keys, open: open, http: client, port: port, name: "gitura mcp"}
	return s, s.load()
}

// load reads the sign-in from keys, where another process on this machine may have refreshed it: a refresh
// rotates both tokens, so a copy kept in memory stops working.
func (s *signIn) load() error {
	v, err := keyring.ServerSignIn(s.keys, s.endpoint)
	if err != nil {
		return err
	}
	// Gone from keys means signed out, as `gitura disconnect` does from another process.
	s.saved = nil
	var sv saved
	if v != "" && json.Unmarshal([]byte(v), &sv) == nil && sv.ClientID != "" {
		s.saved = &sv
	}
	return nil
}

// lock holds the machine-wide sign-in lock, so one process at a time reads, refreshes and saves the token.
func (s *signIn) lock() (func(), error) {
	dir, err := keyring.StateDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return filelock.Lock(filepath.Join(dir, "sign-in.lock"))
}

// TokenSource returns the saved token, refreshed when it has expired; none when there is no usable sign-in,
// so the server's 401 starts a new one.
func (s *signIn) TokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := s.load(); err != nil {
		return nil, err
	}
	if s.saved == nil || s.saved.Token == nil {
		return nil, nil
	}
	cfg := oauth2.Config{ClientID: s.saved.ClientID, Endpoint: oauth2.Endpoint{TokenURL: s.saved.TokenURL, AuthStyle: oauth2.AuthStyleInParams}}
	tok, err := cfg.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, s.http), s.saved.Token).Token()
	if re, ok := errors.AsType[*oauth2.RetrieveError](err); ok && re.ErrorCode == "invalid_grant" {
		// The refresh token expired or was revoked in Settings: sign in again, as the same client.
		s.saved.Token = nil
		return nil, s.persist()
	}
	if err != nil {
		return nil, err
	}
	if tok.AccessToken != s.saved.Token.AccessToken {
		s.saved.Token = tok
		if err := s.persist(); err != nil {
			return nil, err
		}
	}
	return oauth2.StaticTokenSource(tok), nil
}

// refreshedElsewhere reports whether keys holds another token than the one req was sent with: another process
// signed in or refreshed it meanwhile, so retrying req is enough.
func (s *signIn) refreshedElsewhere(req *http.Request) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	if err := s.load(); err != nil {
		return false, err
	}
	sent := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
	return s.saved != nil && s.saved.Token != nil && s.saved.Token.AccessToken != sent, nil
}

// expire marks the saved token expired when it is still sent, the one the server refused, so the next use
// refreshes it, or finds the sign-in gone when it was revoked.
func (s *signIn) expire(sent string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.load(); err != nil {
		return err
	}
	if s.saved == nil || s.saved.Token == nil || s.saved.Token.AccessToken != sent {
		return nil
	}
	s.saved.Token.Expiry = time.Unix(1, 0)
	return s.persist()
}

// accessToken is the current access token, for the bridge's own requests beside MCP.
func (s *signIn) accessToken(ctx context.Context) (string, error) {
	ts, err := s.TokenSource(ctx)
	if err != nil {
		return "", err
	}
	if ts == nil {
		return "", errors.New("not signed in")
	}
	tok, err := ts.Token()
	if err != nil {
		return "", err
	}
	return tok.AccessToken, nil
}

func (s *signIn) persist() error {
	v := ""
	if s.saved != nil {
		b, err := json.Marshal(s.saved)
		if err != nil {
			return err
		}
		v = string(b)
	}
	return keyring.SaveServerSignIn(s.keys, s.endpoint, v)
}

// retryWithoutSignIn reports whether the request that got a 401 only needs retrying, as another process
// refreshed the token meanwhile; ErrSignInNeeded when it needs a sign-in but there is no browser to open.
func (s *signIn) retryWithoutSignIn(req *http.Request) (bool, error) {
	newer, err := s.refreshedElsewhere(req)
	if err != nil || newer {
		return newer, err
	}
	if s.open == nil {
		return false, ErrSignInNeeded
	}
	return false, nil
}

// Authorize runs MCP sign-in: it registers the bridge with the server's authorization server unless it kept
// a client from an earlier sign-in, has the user allow it in the browser, and saves the tokens it gets. With no
// browser to open it returns ErrSignInNeeded instead.
func (s *signIn) Authorize(ctx context.Context, req *http.Request, resp *http.Response) error {
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		return nil
	}
	if retry, err := s.retryWithoutSignIn(req); retry || err != nil {
		return err
	}
	prm, asm, err := s.discover(ctx, resp)
	if err != nil {
		return err
	}
	return s.signInWith(ctx, asm, prm.Resource)
}

// signInWith signs in with asm, for resource ("" for none), and saves the tokens.
func (s *signIn) signInWith(ctx context.Context, asm *oauthex.AuthServerMeta, resource string) error {
	s.mu.Lock()
	client := ""
	if s.saved != nil {
		client = s.saved.ClientID
	}
	s.mu.Unlock()
	// A saved client signs in again as itself; none, or one the server lost, registers anew.
	err := errInvalidClient
	var token *oauth2.Token
	if client != "" {
		token, err = s.authorizeCode(ctx, asm, client, resource)
	}
	if errors.Is(err, errInvalidClient) {
		if client, err = s.register(ctx, asm); err == nil {
			token, err = s.authorizeCode(ctx, asm, client, resource)
		}
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = &saved{ClientID: client, TokenURL: asm.TokenEndpoint, Token: token}
	return s.persist()
}

// register registers the bridge with the server's authorization server and returns its client ID.
func (s *signIn) register(ctx context.Context, asm *oauthex.AuthServerMeta) (string, error) {
	host, err := os.Hostname()
	if err != nil {
		host = "this computer"
	}
	reg, err := oauthex.RegisterClient(ctx, asm.RegistrationEndpoint, &oauthex.ClientRegistrationMetadata{
		RedirectURIs: []string{"http://127.0.0.1" + callbackPath}, ClientName: s.name + " on " + host,
		TokenEndpointAuthMethod: "none", GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"},
	}, s.http)
	if err != nil {
		return "", fmt.Errorf("sign-in: register: %w", err)
	}
	return reg.ClientID, nil
}

// discover finds the endpoint's resource metadata from the 401 resp, and its authorization server's metadata.
func (s *signIn) discover(ctx context.Context, resp *http.Response) (*oauthex.ProtectedResourceMetadata, *oauthex.AuthServerMeta, error) {
	challenges, err := oauthex.ParseWWWAuthenticate(resp.Header.Values("WWW-Authenticate"))
	if err != nil {
		return nil, nil, fmt.Errorf("sign-in: %w", err)
	}
	prm, err := oauthex.GetProtectedResourceMetadata(ctx, resourceMetadataURL(challenges), s.endpoint, s.http)
	if err != nil || prm == nil || len(prm.AuthorizationServers) == 0 {
		return nil, nil, fmt.Errorf("sign-in: %s has no MCP sign-in: %w", s.endpoint, err)
	}
	asm, err := auth.GetAuthServerMetadata(ctx, prm.AuthorizationServers[0], s.http)
	if err != nil || asm == nil || asm.RegistrationEndpoint == "" {
		return nil, nil, fmt.Errorf("sign-in: %s's authorization server can't register the bridge: %w", s.endpoint, err)
	}
	return prm, asm, nil
}

func resourceMetadataURL(challenges []oauthex.Challenge) string {
	for _, c := range challenges {
		if u := c.Params["resource_metadata"]; c.Scheme == "bearer" && u != "" {
			return u
		}
	}
	return ""
}

// authorizeCode has the user allow clientID on the consent page and exchanges the code that gives, which the user
// pastes or the browser brings back.
func (s *signIn) authorizeCode(ctx context.Context, asm *oauthex.AuthServerMeta, clientID, resource string) (*oauth2.Token, error) {
	paste, err := s.usePaste(ctx, asm)
	if err != nil {
		return nil, err
	}
	if paste {
		return s.pasteCode(ctx, asm, clientID, resource)
	}
	return s.browserCode(ctx, asm, clientID, resource)
}

// oauthConfig is clientID's sign-in with asm, whose code goes to redirectURI.
func oauthConfig(asm *oauthex.AuthServerMeta, clientID, redirectURI string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:    clientID,
		Endpoint:    oauth2.Endpoint{AuthURL: asm.AuthorizationEndpoint, TokenURL: asm.TokenEndpoint, AuthStyle: oauth2.AuthStyleInParams},
		RedirectURL: redirectURI,
	}
}

// authParams are the consent page link's parameters beyond oauth2's own.
func (s *signIn) authParams(verifier, resource string) []oauth2.AuthCodeOption {
	params := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	if resource != "" {
		params = append(params, oauth2.SetAuthURLParam("resource", resource))
	}
	if s.scope != "" {
		params = append(params, oauth2.SetAuthURLParam("scope", s.scope))
	}
	return params
}

// exchangeParams are the code exchange's parameters beyond oauth2's own.
func exchangeParams(verifier, resource string) []oauth2.AuthCodeOption {
	params := []oauth2.AuthCodeOption{oauth2.VerifierOption(verifier)}
	if resource != "" {
		params = append(params, oauth2.SetAuthURLParam("resource", resource))
	}
	return params
}

// browserCode opens the consent page in the browser, waits for the code on a loopback port and exchanges it.
func (s *signIn) browserCode(ctx context.Context, asm *oauthex.AuthServerMeta, clientID, resource string) (*oauth2.Token, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("sign-in: callback port %d is already in use; stop what holds it or pick another --callback-port", s.port)
	}
	if err != nil {
		return nil, fmt.Errorf("sign-in: %w", err)
	}
	cfg := oauthConfig(asm, clientID, fmt.Sprintf("http://%s%s", ln.Addr(), callbackPath))
	verifier, state := oauth2.GenerateVerifier(), rand.Text()
	link := cfg.AuthCodeURL(state, s.authParams(verifier, resource)...)
	fmt.Fprintf(os.Stderr, "gitura: sign in to %s in your browser:\n  %s\n", s.endpoint, link)
	if err := s.open(link); err != nil {
		fmt.Fprintf(os.Stderr, "gitura: could not open the browser (%v); open the link above.\n", err)
		s.remoteHint(ln.Addr().(*net.TCPAddr).Port)
	} else if os.Getenv("SSH_CONNECTION") != "" {
		s.remoteHint(ln.Addr().(*net.TCPAddr).Port)
	}
	code, err := waitForCode(ctx, ln, state)
	if err != nil {
		return nil, err
	}
	return cfg.Exchange(context.WithValue(ctx, oauth2.HTTPClient, s.http), code, exchangeParams(verifier, resource)...)
}

// remoteHint tells a user on another computer how to sign in from there, as the browser comes back to port on
// this one.
func (s *signIn) remoteHint(port int) {
	if s.port == 0 && s.paste == nil {
		fmt.Fprintf(os.Stderr, "gitura: to sign in from another computer, run this in a terminal here: %s\n", s.codeCommand())
		return
	}
	if s.port == 0 {
		fmt.Fprintf(os.Stderr, "gitura: to sign in from another computer, run again with --callback-port N and forward it: ssh -L N:127.0.0.1:N <this host>\n")
		return
	}
	host, err := os.Hostname()
	if err != nil {
		host = "<this host>"
	}
	fmt.Fprintf(os.Stderr, "gitura: from another computer, forward the port first: ssh -L %d:127.0.0.1:%d %s\n", port, port, host)
}

// codeCommand is the command that signs in with a pasted code instead.
func (s *signIn) codeCommand() string {
	if s.scope == appScope {
		return "gitura connect --code " + shellQuote(strings.TrimSuffix(s.endpoint, apiPath))
	}
	return "gitura mcp login --code --server " + shellQuote(s.endpoint)
}

// shellQuote quotes arg as one word for a POSIX shell.
func shellQuote(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// SignIn signs in to the gitura server at endpoint and saves the token in keys, or checks the saved one,
// without serving any tools: `gitura mcp login`, for a terminal on a host the agent's bridge runs on later.
// paste, when not nil, has the user paste a code instead of the browser coming back to callbackPort.
func SignIn(ctx context.Context, endpoint string, keys keyring.Store, open func(string) error, callbackPort int, paste *Paste) error {
	s, err := newSignIn(endpoint, keys, open, http.DefaultClient, callbackPort)
	if err != nil {
		return err
	}
	s.paste = paste
	client := mcp.NewClient(&mcp.Implementation{Name: "gitura-bridge"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, OAuthHandler: s, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", endpoint, err)
	}
	return session.Close()
}

// waitForCode serves the loopback redirect on ln until it brings a code for state, or the wait ends.
func waitForCode(ctx context.Context, ln net.Listener, state string) (string, error) {
	type result struct {
		code string
		err  error
	}
	got := make(chan result, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != callbackPath {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		var res result
		switch {
		case q.Get("state") != state:
			http.Error(w, "This sign-in is out of date. Try again from your agent.", http.StatusBadRequest)
			return
		case q.Get("error") == "invalid_client":
			res.err = errInvalidClient
			http.Error(w, "Signing the agent in again. You can close this tab.", http.StatusOK)
		case q.Get("error") != "":
			res.err = fmt.Errorf("sign-in: the server answered %s", q.Get("error"))
			http.Error(w, "You didn't allow the agent. You can close this tab.", http.StatusOK)
		default:
			res.code = q.Get("code")
			http.Error(w, "You're signed in. You can close this tab.", http.StatusOK)
		}
		select {
		case got <- res:
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()
	ctx, cancel := context.WithTimeout(ctx, signInWait)
	defer cancel()
	select {
	case res := <-got:
		if res.err == nil && strings.TrimSpace(res.code) == "" {
			res.err = errors.New("sign-in: the server sent no code")
		}
		return res.code, res.err
	case <-ctx.Done():
		return "", fmt.Errorf("sign-in: no answer from the browser: %w", ctx.Err())
	}
}
