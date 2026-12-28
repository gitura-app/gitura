package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"app/internal/keyring"
	"app/internal/logger"
	"app/internal/model"
	"app/internal/remote"
	"app/internal/settings"
)

// followed is the gitura server the desktop app follows, with the event stream it reads from it.
type followed struct {
	server *remote.Server
	proxy  http.Handler
	stop   context.CancelFunc
}

// ServerForward returns the handler that forwards a's inbox, guided review and design grill routes to the
// gitura server a follows; nil when a follows none, and on the server build.
func ServerForward(a *App) http.Handler {
	if f := a.followed.Load(); f != nil {
		return f.proxy
	}
	return nil
}

// relayed maps each server event the app passes on to its frontend to the payload it decodes.
var relayed = map[string]func([]byte) (any, error){
	"inbox:updated":    decodeAs[model.InboxUpdate],
	"guide:updated":    decodeAs[model.GuideUpdate],
	"grill:updated":    decodeAs[model.GrillUpdate],
	"proposal:updated": decodeAs[model.ProposalUpdate],
	"guide:open":       nil,
	"grill:open":       nil,
}

func decodeAs[T any](data []byte) (any, error) {
	var v T
	err := json.Unmarshal(data, &v)
	return v, err
}

// startFollowing follows the server settings.toml names, when it names one; at startup.
func (a *App) startFollowing() {
	cfg, err := settings.Load()
	if err == nil && cfg.Server == "" {
		return
	}
	if err == nil {
		var s *remote.Server
		if s, err = newServer(cfg.Server, 0); err == nil {
			a.follow(s)
			return
		}
	}
	logger.L.Warn("could not follow the gitura server in settings.toml; showing this machine's own inbox, reviews and grills", "server", cfg.Server, "err", err)
}

// follow makes s the server a follows, in place of any other, and relays its events to the frontend.
func (a *App) follow(s *remote.Server) {
	ctx, stop := context.WithCancel(a.ctx)
	if old := a.followed.Swap(&followed{server: s, proxy: s.Handler(UIPrefix), stop: stop}); old != nil {
		old.stop()
	}
	go s.Follow(ctx, a.reloadFollowed, a.relay)
}

// unfollow stops following a server, and returns the one a followed; nil when none.
func (a *App) unfollow() *remote.Server {
	old := a.followed.Swap(nil)
	if old == nil {
		return nil
	}
	old.stop()
	return old.server
}

// relay passes one of the followed server's events on to the frontend.
func (a *App) relay(e remote.Event) {
	if e.Name == "notice" {
		a.relayNotice(e.Data)
		return
	}
	decode, ok := relayed[e.Name]
	if !ok {
		return
	}
	if decode == nil {
		// An agent started a review or grill: bring the window forward, as a start on this machine does.
		raiseWindow()
		a.emit(e.Name)
		return
	}
	v, err := decode(e.Data)
	if err != nil {
		logger.L.Warn("server event: bad payload", "event", e.Name, "err", err)
		return
	}
	a.emit(e.Name, v)
}

// relayNotice shows a notice the followed server sent, from the window serving agents only, as one this machine
// raised would be.
func (a *App) relayNotice(data []byte) {
	if !a.serveMCP {
		return
	}
	var n model.Notice
	if err := json.Unmarshal(data, &n); err != nil {
		logger.L.Warn("server event: bad payload", "event", "notice", "err", err)
		return
	}
	a.notify(n)
}

// reloadFollowed has the frontend reload its lists and look for a review or grill to open, after following
// a server or reconnecting to it, as it may have missed events meanwhile.
func (a *App) reloadFollowed() {
	a.emit("inbox:updated", model.InboxUpdate{})
	a.emit("guide:updated", model.GuideUpdate{})
	a.emit("grill:updated", model.GrillUpdate{})
	a.emit("proposal:updated", model.ProposalUpdate{})
	a.emit("guide:open")
	a.emit("grill:open")
}

// GetServerLink returns the gitura server the app follows and whether it is signed in to it.
//
// Error prefix: "keyring:".
func (a *App) GetServerLink() (model.ServerLink, error) {
	f := a.followed.Load()
	if f == nil {
		return model.ServerLink{}, nil
	}
	in, err := f.server.SignedIn()
	return model.ServerLink{URL: f.server.URL(), SignedIn: in}, err
}

// ConnectServer signs the app in to the gitura server at url in the browser, waiting up to five minutes, then
// follows it: the inbox, guided reviews and design grills are the server's from then on, and `gitura mcp` and
// `gitura inbox` on this machine relay to it, signed in through the app's sign-in.
//
// Error prefixes: "validation:", "server:", "keyring:".
func (a *App) ConnectServer(url string) (model.ServerLink, error) {
	gen := a.serverGen.Add(1)
	s, err := signInServer(a.ctx, url, 0, nil, func(s *remote.Server, err error) error {
		a.serverMu.Lock()
		defer a.serverMu.Unlock()
		return a.discard(s, err)
	})
	if err != nil {
		return model.ServerLink{}, err
	}
	return a.connect(gen, s)
}

// LinkServer does what ConnectServer does from the command line, for `gitura connect`, with the browser coming
// back to callbackPort (0 picks a free one), or the user pasting a code when paste is not nil, and returns the
// server's address: a running app follows it from its next start.
func LinkServer(ctx context.Context, url string, callbackPort int, paste *remote.Paste) (string, error) {
	// Read when discarding, not before the browser wait: another process may have connected meanwhile.
	discard := func(s *remote.Server, err error) error {
		cfg, lerr := settings.Load()
		if lerr != nil {
			return errors.Join(err, lerr)
		}
		return discardSignIn(ctx, s, cfg.Server, err)
	}
	s, err := signInServer(ctx, url, callbackPort, paste, discard)
	if err != nil {
		return "", err
	}
	if err := saveServer(ctx, s, settings.Update); err != nil {
		return "", discard(s, err)
	}
	return s.URL(), nil
}

// newServer returns the link to the gitura server at url, with the app's sign-in to it.
func newServer(url string, callbackPort int) (*remote.Server, error) {
	keys, err := remote.SignInStore(url)
	if err != nil {
		return nil, err
	}
	return remote.NewServer(url, keys, remote.OpenBrowser, callbackPort)
}

// signInServer signs the app in to the gitura server at url in the browser, waiting up to five minutes, and
// checks that the server serves desktop apps; when it doesn't, discard gets the sign-in to sign out.
func signInServer(ctx context.Context, url string, callbackPort int, paste *remote.Paste, discard func(*remote.Server, error) error) (*remote.Server, error) {
	s, err := newServer(url, callbackPort)
	if err != nil {
		return nil, err
	}
	s.UsePaste(paste)
	if err := s.SignIn(ctx); err != nil {
		return nil, err
	}
	// A server older than the desktop's /api routes still signs the app in, with an agent's sign-in.
	if err := s.Call(ctx, http.MethodGet, "/inbox/count", nil, nil); err != nil {
		return nil, discard(s, fmt.Errorf("server: %s signed the app in but doesn’t serve desktop apps. It may need an update. (%w)", s.URL(), err))
	}
	return s, nil
}

// connect follows s, signed in, unless a connect or disconnect started after this one (generation gen): the
// browser sign-in may finish after a later one does, and the user's latest choice stands.
func (a *App) connect(gen uint64, s *remote.Server) (model.ServerLink, error) {
	// Taken before the bridge's sign-in, so a disconnect still signing the bridge out can't sign out this one.
	a.serverMu.Lock()
	defer a.serverMu.Unlock()
	if a.serverGen.Load() != gen {
		return model.ServerLink{}, a.discard(s, fmt.Errorf("server: Didn’t connect to %s, since you connected or disconnected meanwhile", s.URL()))
	}
	if err := saveServer(a.ctx, s, a.updateConfig); err != nil {
		return model.ServerLink{}, a.discard(s, err)
	}
	a.follow(s)
	return model.ServerLink{URL: s.URL(), SignedIn: true}, nil
}

// saveServer saves s as the server in settings.toml through update, and signs the bridge on this machine in to
// it with the app's sign-in.
func saveServer(ctx context.Context, s *remote.Server, update func(func(*settings.Config) error) (settings.Config, error)) error {
	if _, err := update(func(cfg *settings.Config) error {
		cfg.Server = s.URL()
		return nil
	}); err != nil {
		return err
	}
	if err := signInBridge(ctx, s); err != nil {
		logger.L.Warn("could not sign gitura mcp in with the app's sign-in; it signs in through the browser on first use", "server", s.URL(), "err", err)
	}
	return nil
}

// discard signs out s's sign-in, which a connect that failed with err got, unless a follows that server and
// shares it; it returns err, with why the sign-out failed when it did. The caller holds serverMu.
func (a *App) discard(s *remote.Server, err error) error {
	followed := ""
	if f := a.server(); f != nil {
		followed = f.URL()
	}
	return discardSignIn(a.ctx, s, followed, err)
}

// discardSignIn signs out s's sign-in, which a connect that failed with err got, unless s is followed, the
// server the app follows, and shares its sign-in; it returns err, with why the sign-out failed when it did.
func discardSignIn(ctx context.Context, s *remote.Server, followed string, err error) error {
	if names(followed, s.URL()) {
		return err
	}
	if serr := s.SignOut(ctx); serr != nil {
		return fmt.Errorf("%w. %s", err, strings.TrimPrefix(serr.Error(), "server: "))
	}
	return err
}

// DisconnectServer stops following the gitura server and signs the app, and `gitura mcp` on this machine, out
// of it: the inbox, guided reviews and design grills are this machine's own again. The app stops following even
// when the server can't be reached to revoke the sign-ins, which the error then says.
//
// Error prefixes: "server:", "keyring:".
func (a *App) DisconnectServer() error {
	// Held through both sign-outs, so a connect meanwhile can't have its new sign-ins signed out.
	a.serverMu.Lock()
	defer a.serverMu.Unlock()
	a.serverGen.Add(1)
	s, err := a.stopFollowing()
	if err != nil {
		return err
	}
	a.reloadFollowed()
	if s == nil {
		return nil
	}
	return signOutServer(a.ctx, s)
}

// UnlinkServer does what DisconnectServer does from the command line, for `gitura disconnect`, and returns the
// server it disconnected from; "" when the app followed none. A running app stops following it at its next start.
func UnlinkServer(ctx context.Context) (string, error) {
	cfg, err := settings.Load()
	if err != nil || cfg.Server == "" {
		return "", err
	}
	s, err := newServer(cfg.Server, 0)
	if err != nil {
		return "", err
	}
	if in, serr := s.SignedIn(); serr == nil && !in {
		// Over ssh, say, this terminal may not reach the keyring the app signed in with.
		logger.L.Warn("found no sign-in to the server to revoke here; if the app signed in from another session, sign it out in the server's Settings → Agents", "server", s.URL())
	}
	// Signed out before the setting is cleared, so a sign-out that fails here leaves it for a retry; one only the
	// server failed to revoke ("server:") still disconnects, as Settings does.
	err = signOutServer(ctx, s)
	if err != nil && !strings.HasPrefix(err.Error(), "server:") {
		return "", err
	}
	if _, uerr := settings.Update(func(cfg *settings.Config) error {
		// A `gitura connect` meanwhile may have saved another server, whose sign-ins stay.
		if names(cfg.Server, s.URL()) {
			cfg.Server = ""
		}
		return nil
	}); uerr != nil {
		return "", errors.Join(err, uerr)
	}
	return s.URL(), err
}

// names reports whether setting, the server as settings.toml keeps it, names the server at url.
func names(setting, url string) bool {
	u, err := remote.ServerURL(setting)
	return err == nil && u == url
}

// signOutServer signs the app, and `gitura mcp` on this machine, out of s; the error says which sign-out failed,
// prefixed "server:" only when every sign-out here went through and the server failed to revoke one.
func signOutServer(ctx context.Context, s *remote.Server) error {
	err := s.SignOut(ctx)
	if berr := signOutBridge(ctx, s); berr != nil {
		logger.L.Warn("could not sign gitura mcp out of the server", "server", s.URL(), "err", berr)
		if !strings.HasPrefix(berr.Error(), "server:") {
			return errors.Join(berr, err) // this machine's failure first, so the error doesn't read "server:"
		}
		if err == nil {
			err = berr
		}
	}
	return err
}

// stopFollowing stops following, clears the server setting when it names the server a followed, and returns that
// server; nil when none. The caller holds serverMu.
func (a *App) stopFollowing() (*remote.Server, error) {
	if _, err := a.updateConfig(func(cfg *settings.Config) error {
		// `gitura connect` may have saved another server since startup; its sign-ins stay, so its setting does too.
		if f := a.server(); f != nil && names(cfg.Server, f.URL()) {
			cfg.Server = ""
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return a.unfollow(), nil
}

// signInBridge signs the bridge on this machine in to s with the app's sign-in, where `gitura mcp` finds it.
func signInBridge(ctx context.Context, s *remote.Server) error {
	keys, err := keyring.SignInStore(s.BridgeEndpoint(), false)
	if err != nil {
		return err
	}
	return s.SignInBridge(ctx, keys)
}

// signOutBridge signs the bridge on this machine out of s.
func signOutBridge(ctx context.Context, s *remote.Server) error {
	keys, err := keyring.SignInStore(s.BridgeEndpoint(), false)
	if err != nil {
		return err
	}
	return s.SignOutBridge(ctx, keys)
}

// server returns the gitura server the app follows; nil when it follows none.
func (a *App) server() *remote.Server {
	if f := a.followed.Load(); f != nil {
		return f.server
	}
	return nil
}
