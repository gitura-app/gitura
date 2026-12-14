package app

import (
	"context"
	"encoding/json"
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
// gitura server a follows; nil when a follows none, and on the server build. It is a function, not a method,
// so Wails doesn't bind it.
func ServerForward(a *App) http.Handler {
	if f := a.followed.Load(); f != nil {
		return f.proxy
	}
	return nil
}

// relayed maps each server event the app passes on to its frontend to the payload it decodes.
var relayed = map[string]func([]byte) (any, error){
	"inbox:updated": decodeAs[model.InboxUpdate],
	"guide:updated": decodeAs[model.GuideUpdate],
	"grill:updated": decodeAs[model.GrillUpdate],
	"guide:open":    nil,
	"grill:open":    nil,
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
	var keys keyring.Store
	if err == nil {
		keys, err = remote.SignInStore(cfg.Server)
	}
	if err == nil {
		var s *remote.Server
		if s, err = remote.NewServer(cfg.Server, keys, remote.OpenBrowser); err == nil {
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

// reloadFollowed has the frontend reload its lists and look for a review or grill to open, after following
// a server or reconnecting to it, as it may have missed events meanwhile.
func (a *App) reloadFollowed() {
	a.emit("inbox:updated", model.InboxUpdate{})
	a.emit("guide:updated", model.GuideUpdate{})
	a.emit("grill:updated", model.GrillUpdate{})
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
	keys, err := remote.SignInStore(url)
	if err != nil {
		return model.ServerLink{}, err
	}
	s, err := remote.NewServer(url, keys, remote.OpenBrowser)
	if err != nil {
		return model.ServerLink{}, err
	}
	if err := s.SignIn(a.ctx); err != nil {
		return model.ServerLink{}, err
	}
	// A server older than the desktop's /api routes still signs the app in, with an agent's sign-in.
	if err := s.Call(a.ctx, http.MethodGet, "/inbox/count", nil, nil); err != nil {
		a.serverMu.Lock()
		defer a.serverMu.Unlock()
		return model.ServerLink{}, a.discard(s, fmt.Errorf("server: %s signed the app in but doesn’t serve desktop apps. It may need an update. (%w)", s.URL(), err))
	}
	return a.connect(gen, s)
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
	if _, err := a.updateConfig(func(cfg *settings.Config) error {
		cfg.Server = s.URL()
		return nil
	}); err != nil {
		return model.ServerLink{}, a.discard(s, err)
	}
	if err := signInBridge(a.ctx, s); err != nil {
		logger.L.Warn("could not sign gitura mcp in with the app's sign-in; it signs in through the browser on first use", "server", s.URL(), "err", err)
	}
	a.follow(s)
	return model.ServerLink{URL: s.URL(), SignedIn: true}, nil
}

// discard signs out s's sign-in, which a connect that failed with err got, unless a follows that server and
// shares it; it returns err, with why the sign-out failed when it did. The caller holds serverMu.
func (a *App) discard(s *remote.Server, err error) error {
	if f := a.server(); f != nil && f.URL() == s.URL() {
		return err
	}
	if serr := s.SignOut(a.ctx); serr != nil {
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
	err = s.SignOut(a.ctx)
	if berr := signOutBridge(a.ctx, s); berr != nil {
		logger.L.Warn("could not sign gitura mcp out of the server", "server", s.URL(), "err", berr)
		if err == nil {
			err = fmt.Errorf("server: Signed out here, but couldn’t revoke gitura mcp’s sign-in on %s. Sign it out in the server’s Settings. (%w)", s.URL(), berr)
		}
	}
	return err
}

// stopFollowing clears the server setting and stops following, and returns the server a followed; nil when none.
// The caller holds serverMu.
func (a *App) stopFollowing() (*remote.Server, error) {
	if _, err := a.updateConfig(func(cfg *settings.Config) error {
		cfg.Server = ""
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
