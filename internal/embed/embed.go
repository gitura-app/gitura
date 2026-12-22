// Package embed guards gitura's UI served on a loopback port to another program on this machine, such as an editor
// showing a pull request in a pane.
package embed

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// EventsPath is the page's event stream, open for as long as the page is.
const EventsPath = "/ui/events"

// Guard lets only the viewer holding Key through to Next. The loopback port is open to every program and web page on
// the machine, and Next acts as the signed-in user without a CSRF check.
//
// A page carries the key in its path, /Key/, and in the path of all it asks for. A cookie would go to every other
// port of this host the browser visits, and so hand the key to whatever listens there.
type Guard struct {
	Next http.Handler
	// Key opens the UI: as ?key= on a page's first load, then as the first segment of the path, or as a bearer token
	// for a program that calls the routes itself.
	Key string
	// Port is the port served, which the Host must name so a rebound DNS name can't reach Next.
	Port string
	// Public reports whether a path holds nothing of the user's, such as the frontend's scripts, which the page asks
	// for without the key; nil is never.
	Public func(path string) bool
	// Ancestors are the origins that may frame the UI.
	Ancestors []string
	// Idle is how long the UI may go without an open page or a request before Start's channel is closed.
	Idle time.Duration
	// Busy reports whether closing now would lose something of the user's, which puts it off; nil is never.
	Busy func() bool

	mu sync.Mutex
	// pages counts the requests being answered, an open page's event stream among them.
	pages  int
	timer  *time.Timer
	closed chan struct{}
	// once: a page that opens while the UI shuts down starts the timer again when it closes.
	once sync.Once
	// stopping ends the event streams; set by Start.
	stopping context.Context
	stop     context.CancelFunc
}

// firstPage is the least time the program gets to open the address it was given, however short Idle is.
const firstPage = 30 * time.Second

// Start begins the wait for the first page and returns the channel closed once nothing has been open for Idle.
func (g *Guard) Start() <-chan struct{} {
	g.closed = make(chan struct{})
	g.stopping, g.stop = context.WithCancel(context.Background())
	g.mu.Lock()
	defer g.mu.Unlock()
	g.timer = time.AfterFunc(max(g.Idle, firstPage), g.expire)
	return g.closed
}

func (g *Guard) expire() {
	busy := g.Busy != nil && g.Busy()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pages > 0 {
		return
	}
	if busy {
		g.timer.Reset(max(g.Idle, time.Second))
		return
	}
	g.once.Do(func() { close(g.closed) })
}

// ServeHTTP sends the key's page load to the page's own path, and hands the viewer's requests on to Next without it.
func (g *Guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != "127.0.0.1:"+g.Port && r.Host != "localhost:"+g.Port {
		http.Error(w, "unknown host", http.StatusMisdirectedRequest)
		return
	}
	w.Header().Set("Content-Security-Policy", "frame-ancestors "+strings.Join(append([]string{"'self'"}, g.Ancestors...), " "))
	w.Header().Set("Referrer-Policy", "no-referrer")
	if key := r.URL.Query().Get("key"); key != "" && r.URL.Path == "/" && r.Method == http.MethodGet {
		g.open(w, r, key)
		return
	}
	r, refusal := g.admit(r)
	if refusal != "" {
		http.Error(w, refusal, http.StatusForbidden)
		return
	}
	g.enter()
	defer g.leave()
	if r.URL.Path == EventsPath {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		defer context.AfterFunc(g.stopping, cancel)()
		r = r.WithContext(ctx)
	}
	g.Next.ServeHTTP(w, r)
}

// admit returns the viewer's own request r as Next answers it, or says why it isn't one.
func (g *Guard) admit(r *http.Request) (_ *http.Request, refusal string) {
	if auth := r.Header.Get("Authorization"); auth != "" {
		// A web page can't send one without asking first (CORS), so it proves the origin as well as the key.
		if token, ok := strings.CutPrefix(auth, "Bearer "); !ok || !g.matches(token) {
			return nil, "wrong key"
		}
		return r, ""
	}
	key, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if !g.matches(key) {
		if g.Public != nil && isRead(r) && g.Public(r.URL.Path) {
			return r, ""
		}
		return nil, "open gitura from the program that embeds it"
	}
	// Only a page of this origin can know the path, but a leaked one must not be enough for another page to write.
	if !isRead(r) && r.Header.Get("Sec-Fetch-Site") != "same-origin" {
		return nil, "cross-origin request"
	}
	return stripped(r, "/"+key), ""
}

// stripped is r with prefix taken off its path.
func stripped(r *http.Request, prefix string) *http.Request {
	out := r.Clone(r.Context())
	out.URL.Path = "/" + strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, prefix), "/")
	// The key needs no escaping, so it leads the escaped form too.
	if r.URL.RawPath != "" {
		out.URL.RawPath = "/" + strings.TrimPrefix(strings.TrimPrefix(r.URL.RawPath, prefix), "/")
	}
	out.RequestURI = out.URL.RequestURI()
	return out
}

func isRead(r *http.Request) bool { return r.Method == http.MethodGet || r.Method == http.MethodHead }

// open redirects the key's page load to the page's own path.
func (g *Guard) open(w http.ResponseWriter, r *http.Request, key string) {
	if !g.matches(key) {
		http.Error(w, "wrong key", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	q.Del("key")
	http.Redirect(w, r, (&url.URL{Path: "/" + g.Key + "/", RawQuery: q.Encode()}).String(), http.StatusSeeOther)
}

// Stop ends the open event streams, which would otherwise hold up a shutdown for as long as their pages are open.
func (g *Guard) Stop() { g.stop() }

func (g *Guard) matches(key string) bool {
	return subtle.ConstantTimeCompare([]byte(key), []byte(g.Key)) == 1
}

func (g *Guard) enter() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pages++
	if g.timer != nil {
		g.timer.Stop()
	}
}

func (g *Guard) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pages--; g.pages == 0 && g.timer != nil {
		g.timer.Reset(g.Idle)
	}
}
