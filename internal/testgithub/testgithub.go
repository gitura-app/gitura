// Package testgithub answers tests' calls to api.github.com, whose address the app's clients can't be given.
package testgithub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type transport struct {
	github http.Handler
	next   http.RoundTripper
}

// RoundTrip answers r when it is for api.github.com.
func (t transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.github.com" {
		return t.next.RoundTrip(r)
	}
	in := r.Clone(r.Context())
	if in.Body == nil {
		in.Body = http.NoBody
	}
	w := httptest.NewRecorder()
	t.github.ServeHTTP(w, in)
	res := w.Result()
	res.Request = r
	return res, in.Body.Close()
}

// Serve answers api.github.com with h until t ends, in place of http.DefaultTransport: a test that uses it can't run
// in parallel, must end the calls it started, and builds its Laravel application first, which needs the real one.
func Serve(t testing.TB, h http.Handler) {
	t.Helper()
	before := http.DefaultTransport
	http.DefaultTransport = transport{h, before}
	t.Cleanup(func() { http.DefaultTransport = before })
}

// PRs is a GitHub on which every pull request exists: owner/repo#N has the title "owner/repo#N for <token>", the head
// "sha<N>", one changed file, a.txt, and no conversation. Each token's user is named like the token.
type PRs struct {
	mu    sync.Mutex
	calls []string
}

// Calls returns the "METHOD /path" of each request so far.
func (p *PRs) Calls() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.calls...)
}

// ServeHTTP answers one request.
func (p *PRs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.calls = append(p.calls, r.Method+" "+r.URL.Path)
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var body string
	var owner, repo string
	var number int
	path := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(path) >= 5 && path[0] == "repos" && path[3] == "pulls" {
		owner, repo = path[1], path[2]
		_, _ = fmt.Sscan(path[4], &number)
	}
	switch {
	case r.URL.Path == "/user":
		body = fmt.Sprintf(`{"login":%q}`, token)
	case r.URL.Path == "/graphql":
		body = answerGraphQL(r)
	case number != 0 && len(path) == 5:
		body = fmt.Sprintf(`{"number":%d,"title":"%s/%s#%d for %s","state":"open","head":{"sha":"sha%d","ref":"feat%d"},"base":{"ref":"main"}}`,
			number, owner, repo, number, token, number, number)
	case number != 0 && path[5] == "files":
		body = `[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-a\n+b"}]`
	default:
		body = `[]`
	}
	_, _ = w.Write([]byte(body)) // #nosec G705 -- a fake GitHub API for tests, answering JSON.
}

// answerGraphQL answers a status query with an open pull request per number asked for, and any other query with a
// pull request without review threads.
func answerGraphQL(r *http.Request) string {
	var req struct {
		Variables map[string]any `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return `{"errors":[{"message":"not JSON"}]}`
	}
	var prs []string
	for name, v := range req.Variables {
		if i, ok := strings.CutPrefix(name, "number"); ok && i != "" {
			prs = append(prs, fmt.Sprintf(`"a%s":{"pullRequest":{"title":"PR %v","state":"OPEN"}}`, i, v))
		}
	}
	if prs == nil {
		return `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[]}}}}}`
	}
	return `{"data":{` + strings.Join(prs, ",") + `}}`
}
