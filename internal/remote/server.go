package remote

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"app/internal/keyring"
)

// appScope is the scope of the desktop app's sign-in; keep in step with models.ScopeApp.
const appScope = "app"

// apiPath is where a gitura server serves the routes of the desktop apps that follow it.
const apiPath = "/api"

// forwardHeaderTimeout bounds the wait for a forwarded request's response headers; it outlasts the slowest
// route, publishing a guided review.
const forwardHeaderTimeout = 5 * time.Minute

// signInTimeout bounds each sign-in request to the server (discovery, refresh, exchange, revocation), which
// holds the sign-in's lock, so a stalled server can't keep Disconnect waiting.
const signInTimeout = 30 * time.Second

// The token exchange that signs the bridge in with the app's token; keep in step with oauth.TokenExchangeGrant
// and oauth.AccessTokenType.
const (
	tokenExchangeGrant = "urn:ietf:params:oauth:grant-type:token-exchange" // #nosec G101 -- a URN, not a credential.
	accessTokenType    = "urn:ietf:params:oauth:token-type:access_token"   // #nosec G101 -- a URN, not a credential.
)

// Server is the desktop app's link to the gitura server it follows: the server keeps the inbox, guided reviews
// and design grills, and the app reaches them at its /api routes, signed in with a token of the app's own
// scope, which an agent's MCP token can't stand in for.
type Server struct {
	base *url.URL
	api  *url.URL
	sign *signIn

	mu  sync.Mutex
	tok *oauth2.Token
}

// ServerURL returns the gitura server at server as the app keeps it: scheme and host, with any path dropped.
func ServerURL(server string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(server))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New("validation: Enter a gitura server’s address, such as https://gitura.example.com")
	}
	if u.Scheme == "http" && !loopback(u.Hostname()) {
		return "", errors.New("validation: Use the server’s https:// address. http:// only works for a server on this computer")
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String(), nil
}

// loopback reports whether host is this computer, the only place a token may go over plain http.
func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// NewServer returns the link to the gitura server at server, with its sign-in kept in keys; open shows the
// sign-in page in the browser, which comes back to callbackPort on 127.0.0.1 (0 picks a free one).
func NewServer(server string, keys keyring.Store, open func(string) error, callbackPort int) (*Server, error) {
	base, err := ServerURL(server)
	if err != nil {
		return nil, err
	}
	s := &Server{}
	if s.base, err = url.Parse(base); err != nil {
		return nil, err
	}
	s.api = &url.URL{Scheme: s.base.Scheme, Host: s.base.Host, Path: apiPath}
	if s.sign, err = newSignIn(s.api.String(), keys, open, &http.Client{Timeout: signInTimeout, CheckRedirect: sameServer}, callbackPort); err != nil {
		return nil, err
	}
	s.sign.scope, s.sign.name = appScope, "gitura app"
	return s, nil
}

// UsePaste has SignIn finish with a code the user pastes, unless p is nil.
func (s *Server) UsePaste(p *Paste) {
	s.sign.paste = p
}

// SignInStore returns the store that keeps the app's sign-in to server, as keyring.SignInStore does the bridge's.
func SignInStore(server string) (keyring.Store, error) {
	base, err := ServerURL(server)
	if err != nil {
		return nil, err
	}
	return keyring.SignInStore(base+apiPath, false)
}

// URL returns the server's address.
func (s *Server) URL() string {
	return s.base.String()
}

// authServer returns the server's authorization-server metadata.
func (s *Server) authServer(ctx context.Context) (*oauthex.AuthServerMeta, error) {
	asm, err := auth.GetAuthServerMetadata(ctx, s.base.String(), s.sign.http)
	if err == nil && (asm == nil || asm.RegistrationEndpoint == "" || asm.RevocationEndpoint == "") {
		err = errors.New("no sign-in metadata")
	}
	return asm, err
}

// SignIn has the user allow the app in a browser and saves its tokens, waiting up to five minutes.
func (s *Server) SignIn(ctx context.Context) error {
	asm, err := s.authServer(ctx)
	if err != nil {
		return fmt.Errorf("server: %s isn’t a gitura server you can sign in to. Check the address. (%w)", s.URL(), err)
	}
	s.forget()
	return s.sign.signInWith(ctx, asm, "")
}

// SignedIn reports whether a sign-in is saved; the server may still have revoked it.
func (s *Server) SignedIn() (bool, error) {
	s.sign.mu.Lock()
	defer s.sign.mu.Unlock()
	if err := s.sign.load(); err != nil {
		return false, err
	}
	return s.sign.saved != nil && s.sign.saved.Token != nil, nil
}

// SignOut deletes the saved sign-in, then revokes it on the server. The sign-in is gone here even when revoking
// fails, which the error then says.
func (s *Server) SignOut(ctx context.Context) error {
	s.sign.mu.Lock()
	// The lock refreshes take, so another process's refresh can't save a rotated token after this deletes it.
	unlock, err := s.sign.lock()
	var sv *saved
	if err == nil {
		if err = s.sign.load(); err == nil {
			sv = s.sign.saved
			s.sign.saved = nil
			err = s.sign.persist()
		}
		unlock()
	}
	s.sign.mu.Unlock()
	s.forget()
	if err != nil || sv == nil || sv.Token == nil {
		return err
	}
	if err := s.revoke(ctx, sv); err != nil {
		return fmt.Errorf("server: Signed out here, but couldn’t revoke the sign-in on %s. Sign the app out in the server’s Settings. (%w)", s.URL(), err)
	}
	return nil
}

// revoke revokes sv's sign-in on the server.
func (s *Server) revoke(ctx context.Context, sv *saved) error {
	asm, err := s.authServer(ctx)
	if err != nil {
		return err
	}
	form := url.Values{"client_id": {sv.ClientID}, "token": {sv.Token.RefreshToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, asm.RevocationEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := s.sign.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

// BridgeEndpoint returns the server's MCP endpoint, where the bridge on this machine signs in.
func (s *Server) BridgeEndpoint() string {
	return (&url.URL{Scheme: s.base.Scheme, Host: s.base.Host, Path: "/mcp"}).String()
}

// bridge returns the bridge's sign-in to the server, kept in keys.
func (s *Server) bridge(keys keyring.Store) (*signIn, error) {
	return newSignIn(s.BridgeEndpoint(), keys, nil, s.sign.http, 0)
}

// SignInBridge signs the bridge on this machine (`gitura mcp` and `gitura inbox`) in to the server, its sign-in
// kept in keys, by trading the app's token for an agent's: the user allows the app once, not each. A bridge
// already signed in keeps its sign-in.
func (s *Server) SignInBridge(ctx context.Context, keys keyring.Store) error {
	// Before the bridge's lock: the app's token may need a refresh, which takes the same lock.
	app, err := s.Token()
	if err != nil {
		return err
	}
	b, err := s.bridge(keys)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	unlock, err := b.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := b.load(); err != nil || (b.saved != nil && b.saved.Token != nil) {
		return err
	}
	asm, err := s.authServer(ctx)
	if err != nil {
		return err
	}
	return s.exchangeFor(ctx, b, asm, app.AccessToken)
}

// exchangeFor trades the app's access token for a sign-in of b, as the client b kept from an earlier sign-in,
// else as one it registers, and saves it.
func (s *Server) exchangeFor(ctx context.Context, b *signIn, asm *oauthex.AuthServerMeta, app string) error {
	client := ""
	if b.saved != nil {
		client = b.saved.ClientID
	}
	err := errInvalidClient
	var tok *oauth2.Token
	if client != "" {
		tok, err = s.exchange(ctx, asm.TokenEndpoint, client, app)
	}
	if errors.Is(err, errInvalidClient) {
		if client, err = b.register(ctx, asm); err == nil {
			tok, err = s.exchange(ctx, asm.TokenEndpoint, client, app)
		}
	}
	if err != nil {
		return err
	}
	b.saved = &saved{ClientID: client, TokenURL: asm.TokenEndpoint, Token: tok}
	return b.persist()
}

// exchanged is a token response, or its error.
type exchanged struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
}

// exchange trades the app's access token app at tokenURL for an agent's tokens of client.
func (s *Server) exchange(ctx context.Context, tokenURL, client, app string) (*oauth2.Token, error) {
	form := url.Values{"grant_type": {tokenExchangeGrant}, "client_id": {client}, "subject_token": {app}, "subject_token_type": {accessTokenType}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := s.sign.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	var out exchanged
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("token exchange: %s: %w", res.Status, err)
	}
	switch {
	case out.Error == "invalid_client":
		return nil, errInvalidClient
	case res.StatusCode != http.StatusOK || out.AccessToken == "":
		return nil, fmt.Errorf("token exchange: %s %s", res.Status, out.Error)
	}
	return &oauth2.Token{AccessToken: out.AccessToken, TokenType: out.TokenType, RefreshToken: out.RefreshToken, Expiry: time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)}, nil
}

// SignOutBridge signs the bridge on this machine out of the server: it forgets the bridge's token and revokes
// it, but keeps its client, so a later sign-in still gets the replies the server queues for it.
func (s *Server) SignOutBridge(ctx context.Context, keys keyring.Store) error {
	b, err := s.bridge(keys)
	if err != nil {
		return err
	}
	sv, err := takeToken(b)
	if err != nil || sv == nil {
		return err
	}
	if err := s.revoke(ctx, sv); err != nil {
		return fmt.Errorf("server: Signed out here, but couldn’t revoke gitura mcp’s sign-in on %s. Sign it out in the server’s Settings. (%w)", s.URL(), err)
	}
	return nil
}

// takeToken removes b's token from its saved sign-in and returns the sign-in it had; nil when it had none.
func takeToken(b *signIn) (*saved, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	unlock, err := b.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := b.load(); err != nil || b.saved == nil || b.saved.Token == nil {
		return nil, err
	}
	had := *b.saved
	b.saved.Token = nil
	return &had, b.persist()
}

// Token returns the access token, refreshed when it expires; ErrSignInNeeded with no usable sign-in. A valid
// one is kept in memory, so most requests don't read the keyring.
func (s *Server) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tok.Valid() {
		return s.tok, nil
	}
	ts, err := s.sign.TokenSource(context.Background())
	if err != nil {
		return nil, err
	}
	if ts == nil {
		return nil, ErrSignInNeeded
	}
	if s.tok, err = ts.Token(); err != nil {
		return nil, err
	}
	return s.tok, nil
}

// forget drops the token kept in memory.
func (s *Server) forget() {
	s.mu.Lock()
	s.tok = nil
	s.mu.Unlock()
}

// refused handles the server refusing req's token: the next request refreshes it, which finds the sign-in gone
// when the user signed the app out on the server.
func (s *Server) refused(req *http.Request) error {
	s.forget()
	if err := s.sign.expire(strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")); err != nil {
		return err
	}
	return ErrSignInNeeded
}

func (s *Server) client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: sameServer, Transport: &oauth2.Transport{Source: s, Base: forwardTransport}}
}

// forwardTransport is http.DefaultTransport with a bound on the wait for response headers, so a server that
// stalls fails the request rather than leave it hanging; bodies, such as the event stream, stay unbounded.
var forwardTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = forwardHeaderTimeout
	return t
}()

// sameServer refuses a redirect to another scheme or host: the request carries a token, which oauth2.Transport
// adds again on every hop.
func sameServer(req *http.Request, via []*http.Request) error {
	if from := via[0].URL; req.URL.Scheme != from.Scheme || req.URL.Host != from.Host {
		return fmt.Errorf("refused a redirect from %s to %s://%s", from.Host, req.URL.Scheme, req.URL.Host)
	}
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return nil
}

// failure is the JSON error body the frontend reads the message of.
type failure struct {
	Message string `json:"message"`
}

// unreachable is what the app says when the server can't be reached.
func unreachable(server string, err error) string {
	return fmt.Sprintf("server: Couldn’t reach %s. Check your connection, then try again. (%v)", server, err)
}

// signInAgain is what the app says when the server refuses its sign-in.
func (s *Server) signInAgain() string {
	return fmt.Sprintf("server: Sign in to %s again in Settings.", s.URL())
}

// Handler forwards the app's requests under prefix to the server's /api routes of the same path, signed in.
func (s *Server) Handler(prefix string) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, prefix)
			pr.Out.URL.RawPath = ""
			pr.SetURL(s.api)
			pr.Out.Header.Del("Cookie")
		},
		Transport: &oauth2.Transport{Source: s, Base: forwardTransport},
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode == http.StatusUnauthorized {
				return s.refused(res.Request)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			status, msg := http.StatusBadGateway, unreachable(s.URL(), err)
			if errors.Is(err, ErrSignInNeeded) {
				status, msg = http.StatusUnauthorized, s.signInAgain()
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(failure{Message: msg})
		},
	}
}

// Call sends a JSON request to the server's /api route at path and decodes the answer into out, when not nil.
// A failure keeps the server's message, prefix included, as the app's own routes do.
func (s *Server) Call(ctx context.Context, method, path string, in, out any) error {
	req, err := s.jsonRequest(ctx, method, path, in)
	if err != nil {
		return err
	}
	res, err := s.client(time.Minute).Do(req)
	if errors.Is(err, ErrSignInNeeded) {
		return errors.New(s.signInAgain())
	}
	if err != nil {
		return errors.New(unreachable(s.URL(), err))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusUnauthorized {
		if err := s.refused(res.Request); !errors.Is(err, ErrSignInNeeded) {
			return err
		}
		return errors.New(s.signInAgain())
	}
	if res.StatusCode >= 300 {
		return s.failed(res)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// jsonRequest builds a request to the server's /api route at path, with in as its JSON body when not nil.
func (s *Server) jsonRequest(ctx context.Context, method, path string, in any) (*http.Request, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.api.String()+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// failed returns the error a failed response carries: the server's message, prefix included, else its status.
func (s *Server) failed(res *http.Response) error {
	var f failure
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&f) != nil || f.Message == "" {
		f.Message = fmt.Sprintf("server: %s answered %s", s.URL(), res.Status)
	}
	return errors.New(f.Message)
}

// Event is one of the server's change events: its name and its JSON payload.
type Event struct {
	Name string
	Data []byte
}

// Follow streams the server's events to event until ctx ends, reconnecting after a failure with a growing
// pause. connected runs on each connection: the app reloads what it shows, since it may have missed events.
func (s *Server) Follow(ctx context.Context, connected func(), event func(Event)) {
	const minPause, maxPause = time.Second, 30 * time.Second
	pause := minPause
	for {
		started := time.Now()
		err := s.stream(ctx, connected, event)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > maxPause {
			pause = minPause
		}
		if errors.Is(err, ErrSignInNeeded) {
			pause = maxPause
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		pause = min(2*pause, maxPause)
	}
}

// stream reads one connection to the server's event stream until it ends.
func (s *Server) stream(ctx context.Context, connected func(), event func(Event)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.api.JoinPath("events").String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	res, err := s.client(0).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusUnauthorized {
		return s.refused(res.Request)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("events: %s", res.Status)
	}
	connected()
	return readEvents(res.Body, event)
}

// readEvents parses a server-sent event stream into events until it ends.
func readEvents(r io.Reader, event func(Event)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var e Event
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if e.Name != "" {
				event(e)
			}
			e = Event{}
		case strings.HasPrefix(line, "event:"):
			e.Name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data := strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " ")
			if e.Data != nil {
				e.Data = append(e.Data, '\n')
			}
			e.Data = append(e.Data, data...)
		}
	}
	return sc.Err()
}
