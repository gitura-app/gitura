package ghapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// etagServer answers with body and ETag "v1", or 304 when the request already holds "v1".
func etagServer(t *testing.T, body string, hits, revalidated *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("X-RateLimit-Remaining", "4999")
		if r.Header.Get("If-None-Match") == `"v1"` {
			revalidated.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("X-RateLimit-Remaining", "5000")
		_, err := io.WriteString(w, body)
		assert.NoError(t, err)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, client *http.Client, url string) (*http.Response, string) {
	t.Helper()
	resp, err := client.Get(url)
	require.NoError(t, err)
	defer func() { require.NoError(t, resp.Body.Close()) }()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(b)
}

func TestETagTransport_RepeatedGet_RevalidatesAndServesCachedBody(t *testing.T) {
	var hits, revalidated atomic.Int32
	srv := etagServer(t, "payload", &hits, &revalidated)
	client := &http.Client{Transport: newETagTransport(http.DefaultTransport, "tok", newETagCache(1<<20))}

	_, first := get(t, client, srv.URL)
	resp, second := get(t, client, srv.URL)

	assert.Equal(t, "payload", first)
	assert.Equal(t, "payload", second)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "4999", resp.Header.Get("X-RateLimit-Remaining"), "the 304's rate-limit headers win")
	assert.Equal(t, int32(1), revalidated.Load())
}

func TestETagTransport_OtherToken_DoesNotShareCache(t *testing.T) {
	var hits, revalidated atomic.Int32
	srv := etagServer(t, "payload", &hits, &revalidated)
	cache := newETagCache(1 << 20)

	get(t, &http.Client{Transport: newETagTransport(http.DefaultTransport, "a", cache)}, srv.URL)
	get(t, &http.Client{Transport: newETagTransport(http.DefaultTransport, "b", cache)}, srv.URL)

	assert.Equal(t, int32(0), revalidated.Load())
}

func TestETagTransport_CallerConditional_PassesThrough304(t *testing.T) {
	var hits, revalidated atomic.Int32
	srv := etagServer(t, "payload", &hits, &revalidated)
	client := &http.Client{Transport: newETagTransport(http.DefaultTransport, "tok", newETagCache(1<<20))}
	get(t, client, srv.URL)

	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	req.Header.Set("If-None-Match", `"v1"`)
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	assert.Equal(t, http.StatusNotModified, resp.StatusCode)
}

func TestETagCache_OverBudget_EvictsLeastRecent(t *testing.T) {
	c := newETagCache(10)
	c.put(&etagEntry{key: "a", body: make([]byte, 4)})
	c.put(&etagEntry{key: "b", body: make([]byte, 4)})
	c.get("a")
	c.put(&etagEntry{key: "c", body: make([]byte, 4)})

	assert.NotNil(t, c.get("a"))
	assert.Nil(t, c.get("b"))
	assert.NotNil(t, c.get("c"))
	assert.Equal(t, 8, c.size)
}
