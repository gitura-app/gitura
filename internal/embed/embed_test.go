package embed_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"app/internal/embed"
)

func guard(next http.HandlerFunc) *embed.Guard {
	return &embed.Guard{Next: next, Key: "secret", Port: "7000", Ancestors: []string{"http://127.0.0.1:8799"}, Idle: time.Minute}
}

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func send(g *embed.Guard, method, target string, edit func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:7000"+target, nil)
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	return w
}

func sameOrigin(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }

func sameSite(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }

func bearer(key string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key) }
}

func TestGuard_KeyedPageLoad_MovesTheKeyIntoThePathAndNoCookie(t *testing.T) {
	w := send(guard(ok), http.MethodGet, "/?key=secret&pr=acme%2Fapp%231", nil)

	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/secret/?pr=acme%2Fapp%231", w.Header().Get("Location"))
	assert.Empty(t, w.Result().Cookies(), "a cookie would reach this host's other ports")
}

func TestGuard_Requests_OnlyTheViewersPass(t *testing.T) {
	for name, c := range map[string]struct {
		method, target string
		edit           func(*http.Request)
		want           int
	}{
		"viewer":                  {http.MethodGet, "/secret/ui/me", nil, http.StatusOK},
		"no key":                  {http.MethodGet, "/ui/me", nil, http.StatusForbidden},
		"page without key":        {http.MethodGet, "/", nil, http.StatusForbidden},
		"wrong key":               {http.MethodGet, "/?key=guess", nil, http.StatusForbidden},
		"wrong path":              {http.MethodGet, "/guess/ui/me", nil, http.StatusForbidden},
		"key further down":        {http.MethodGet, "/ui/secret/me", nil, http.StatusForbidden},
		"rebound host":            {http.MethodGet, "/secret/", func(r *http.Request) { r.Host = "evil.example:7000" }, http.StatusMisdirectedRequest},
		"own write":               {http.MethodPost, "/secret/ui/pr/merge", sameOrigin, http.StatusOK},
		"another port's write":    {http.MethodPost, "/secret/ui/pr/merge", sameSite, http.StatusForbidden},
		"write of unknown origin": {http.MethodPost, "/secret/ui/pr/merge", nil, http.StatusForbidden},
		"program's write":         {http.MethodPost, "/ui/prs/o/r/1/merge", bearer("secret"), http.StatusOK},
		"program's wrong key":     {http.MethodGet, "/secret/ui/me", bearer("guess"), http.StatusForbidden},
		"script without key":      {http.MethodGet, "/assets/app.js", nil, http.StatusOK},
		"write to a script":       {http.MethodPost, "/assets/app.js", sameOrigin, http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			g := guard(ok)
			g.Public = func(p string) bool { return strings.HasPrefix(p, "/assets/") }
			assert.Equal(t, c.want, send(g, c.method, c.target, c.edit).Code)
		})
	}
}

func TestGuard_KeyInPath_IsNotPassedOn(t *testing.T) {
	for target, want := range map[string]string{
		"/secret/":                   "/",
		"/secret":                    "/",
		"/secret/ui/prs/o/r?key=a":   "/ui/prs/o/r?key=a",
		"/secret/ui/items/a%2Fb/end": "/ui/items/a%2Fb/end",
	} {
		var got *http.Request
		send(guard(func(_ http.ResponseWriter, r *http.Request) { got = r }), http.MethodGet, target, nil)
		assert.Equal(t, want, got.URL.RequestURI())
		assert.Equal(t, want, got.RequestURI)
	}
}

func TestStop_OpenStream_EndsIt(t *testing.T) {
	streaming, ended := make(chan struct{}), make(chan struct{})
	g := guard(func(_ http.ResponseWriter, r *http.Request) {
		close(streaming)
		<-r.Context().Done()
	})
	g.Start()
	go func() {
		send(g, http.MethodGet, "/secret"+embed.EventsPath, nil)
		close(ended)
	}()
	<-streaming
	g.Stop()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("still streaming")
	}
}

func TestGuard_AnyPage_IsFramedOnlyByItsAncestors(t *testing.T) {
	w := send(guard(ok), http.MethodGet, "/secret/", nil)

	assert.Equal(t, "frame-ancestors 'self' http://127.0.0.1:8799", w.Header().Get("Content-Security-Policy"))
}

func TestGuard_OpenPage_KeepsItAliveUntilItCloses(t *testing.T) {
	streaming, closePage := make(chan struct{}), make(chan struct{})
	g := guard(func(http.ResponseWriter, *http.Request) {
		close(streaming)
		<-closePage
	})
	g.Idle = 50 * time.Millisecond
	closed := g.Start()
	go send(g, http.MethodGet, "/secret"+embed.EventsPath, nil)
	<-streaming

	select {
	case <-closed:
		t.Fatal("closed while a page was open")
	case <-time.After(4 * g.Idle):
	}
	close(closePage)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("still open after the page closed")
	}
}

func TestGuard_RequestUnderWayOrBusy_StaysOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var busy atomic.Bool
		g := guard(func(http.ResponseWriter, *http.Request) { <-release })
		g.Idle = time.Second
		g.Busy = busy.Load
		closed := g.Start()
		over := func() bool {
			time.Sleep(time.Minute)
			synctest.Wait()
			select {
			case <-closed:
				return true
			default:
				return false
			}
		}
		go send(g, http.MethodPost, "/ui/prs/o/r/1/review/submit", bearer("secret"))
		assert.False(t, over(), "a submit is under way")

		busy.Store(true)
		close(release)
		assert.False(t, over(), "a review is unsent")

		busy.Store(false)
		assert.True(t, over())
	})
}

func TestStart_ShortIdle_WaitsForTheFirstPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := guard(ok)
		g.Idle = 0
		closed := g.Start()
		time.Sleep(20 * time.Second)
		synctest.Wait()
		select {
		case <-closed:
			t.Fatal("closed before the program could open the page")
		default:
		}
		<-closed
	})
}
