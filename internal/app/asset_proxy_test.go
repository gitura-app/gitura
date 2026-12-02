package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoFileFromURL_GitHubURLForms_ReturnsRefPathCandidates(t *testing.T) {
	cases := []struct {
		in          string
		owner, repo string
		want        []repoFileRef
	}{
		{"https://github.com/o/r/raw/assets/pr-screenshots/a.png", "o", "r",
			[]repoFileRef{{"assets", "pr-screenshots/a.png"}, {"assets/pr-screenshots", "a.png"}}},
		{"https://github.com/o/r/raw/refs/heads/main/a%20b.png", "o", "r", []repoFileRef{{"main", "a b.png"}}},
		{"https://github.com/o/r/blob/main/a.png?raw=true", "o", "r", []repoFileRef{{"main", "a.png"}}},
		{"https://raw.githubusercontent.com/o/r/abc123/a.png", "o", "r", []repoFileRef{{"abc123", "a.png"}}},
		{"https://github.com/o/r/blob/main/a.png", "", "", nil},
		{"https://github.com/user-attachments/assets/1234", "", "", nil},
		{"https://github.com/o/r/raw/main/../../x.png", "", "", nil},
		{"https://avatars.githubusercontent.com/u/1", "", "", nil},
	}
	for _, c := range cases {
		u, _ := url.Parse(c.in)
		owner, repo, got := repoFileFromURL(u)
		if owner != c.owner || repo != c.repo || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got (%q,%q,%v)", c.in, owner, repo, got)
		}
	}
}

// newImageProxyTestApp serves pngBody for ref "main" and "feature/x" and 404s anything else.
func newImageProxyTestApp(t *testing.T, status int) (*App, *atomic.Int32) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		switch r.URL.Query().Get("ref") {
		case "main", "feature/x", "0123456789abcdef0123456789abcdef01234567":
			_, _ = w.Write([]byte("png"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	return &App{ghClient: client}, &hits
}

func renderMarkdownImage(app *App, images *repoImageCache, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	app.handleMarkdownImageProxy(w, httptest.NewRequest(http.MethodGet, target, nil), images)
	return w
}

func TestHandleMarkdownImageProxy_SecondRender_MakesNoUpstreamRequest(t *testing.T) {
	app, hits := newImageProxyTestApp(t, http.StatusOK)
	images := newRepoImageCache()
	for range 2 {
		w := renderMarkdownImage(app, images, "/__markdown-image?owner=o&repo=r&ref=main&path=a.png")
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "png", w.Body.String())
		assert.Equal(t, "image/png", w.Header().Get("Content-Type"))
	}
	assert.Equal(t, int32(1), hits.Load())
}

func TestHandleMarkdownImageProxy_SlashBranchURL_RemembersRefPathSplit(t *testing.T) {
	app, hits := newImageProxyTestApp(t, http.StatusOK)
	images := newRepoImageCache()
	target := "/__markdown-image?url=" + url.QueryEscape("https://github.com/o/r/raw/feature/x/a.png")
	for range 2 {
		w := renderMarkdownImage(app, images, target)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "png", w.Body.String())
	}
	assert.Equal(t, int32(2), hits.Load(), "ref=feature 404 and ref=feature/x hit once each")
}

func TestHandleMarkdownImageProxy_MissingFile_Remembers404(t *testing.T) {
	app, hits := newImageProxyTestApp(t, http.StatusOK)
	images := newRepoImageCache()
	for range 2 {
		w := renderMarkdownImage(app, images, "/__markdown-image?owner=o&repo=r&ref=gone&path=a.png")
		assert.Equal(t, http.StatusNotFound, w.Code)
	}
	assert.Equal(t, int32(1), hits.Load(), "a 404 skips the contents-API fallbacks and is cached")
}

func TestHandleMarkdownImageProxy_UpstreamFailure_NotCached(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		app, hits := newImageProxyTestApp(t, status)
		images := newRepoImageCache()
		w := renderMarkdownImage(app, images, "/__markdown-image?owner=o&repo=r&ref=main&path=a.png")
		assert.Equal(t, http.StatusBadGateway, w.Code)
		first := hits.Load()
		renderMarkdownImage(app, images, "/__markdown-image?owner=o&repo=r&ref=main&path=a.png")
		assert.Equal(t, 2*first, hits.Load(), "status %d", status)
	}
}

func TestHandleMarkdownImageProxy_TTLElapsed_RefetchesBranchOnly(t *testing.T) {
	app, hits := newImageProxyTestApp(t, http.StatusOK)
	images := newRepoImageCache()
	now := time.Now()
	images.now = func() time.Time { return now }
	branch := "/__markdown-image?owner=o&repo=r&ref=main&path=a.png"
	sha := "/__markdown-image?owner=o&repo=r&ref=0123456789abcdef0123456789abcdef01234567&path=a.png"
	renderMarkdownImage(app, images, branch)
	renderMarkdownImage(app, images, sha)
	require.Equal(t, int32(2), hits.Load())

	now = now.Add(repoImageBranchTTL)
	renderMarkdownImage(app, images, branch)
	renderMarkdownImage(app, images, sha)
	assert.Equal(t, int32(3), hits.Load(), "only the branch entry expires")
}

func TestHandleMarkdownImageProxy_DownloadFailsOnce_NotCachedAndRetried(t *testing.T) {
	var downloads, metadata atomic.Int32
	var srv *httptest.Server
	// Per render: the raw request fails, then the contents request, then DownloadContents' identical
	// contents request succeeds without content and points at /dl.
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/dl/a.png":
			if downloads.Add(1) == 1 {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte("upstream error"))
				return
			}
			_, _ = w.Write([]byte("png"))
		case strings.Contains(r.Header.Get("Accept"), "raw"), metadata.Add(1)%2 == 1:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(`{"type":"file","name":"a.png","path":"a.png","download_url":"` + srv.URL + `/dl/a.png"}`))
		}
	}))
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	app, images := &App{ghClient: client}, newRepoImageCache()
	target := "/__markdown-image?owner=o&repo=r&ref=main&path=a.png"

	assert.Equal(t, http.StatusBadGateway, renderMarkdownImage(app, images, target).Code)
	w := renderMarkdownImage(app, images, target)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "png", w.Body.String())
	assert.Equal(t, int32(2), downloads.Load())
}

func TestRepoImageCachePut_OverBudget_EvictsLeastRecentlyUsed(t *testing.T) {
	images := newRepoImageCache()
	images.maxBytes = 30 // two 14-byte entries
	img := &repoImage{body: []byte("0123456789")}
	a, b, c := repoImageKey{"o", "r", "m", "a"}, repoImageKey{"o", "r", "m", "b"}, repoImageKey{"o", "r", "m", "c"}
	images.put(nil, a, img)
	images.put(nil, b, img)
	images.get(nil, a)
	images.put(nil, c, img)
	_, okA := images.get(nil, a)
	_, okB := images.get(nil, b)
	assert.True(t, okA)
	assert.False(t, okB)
}
