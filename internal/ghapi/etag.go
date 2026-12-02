package ghapi

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"sync"
)

const (
	etagCacheBytes = 64 << 20
	etagEntryMax   = 8 << 20
)

// sharedETagCache is process-wide because clients are built per call; entries are scoped by token.
var sharedETagCache = newETagCache(etagCacheBytes)

type etagEntry struct {
	key    string
	etag   string
	header http.Header
	body   []byte
}

// etagCache is an LRU of GET responses bounded by the total size of their bodies.
type etagCache struct {
	mu    sync.Mutex
	max   int
	size  int
	order *list.List
	items map[string]*list.Element
}

func newETagCache(maxBytes int) *etagCache {
	return &etagCache{max: maxBytes, order: list.New(), items: map[string]*list.Element{}}
}

func (c *etagCache) get(key string) *etagEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil
	}
	c.order.MoveToFront(el)
	return el.Value.(*etagEntry)
}

func (c *etagCache) put(e *etagEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.items[e.key]; ok {
		c.remove(old)
	}
	c.items[e.key] = c.order.PushFront(e)
	c.size += len(e.body)
	for c.size > c.max {
		c.remove(c.order.Back())
	}
}

func (c *etagCache) remove(el *list.Element) {
	e := c.order.Remove(el).(*etagEntry)
	delete(c.items, e.key)
	c.size -= len(e.body)
}

// etagTransport revalidates cached GET responses with If-None-Match. GitHub does not count
// a 304 against the REST rate limit, so an unchanged resource costs nothing to re-read.
type etagTransport struct {
	next  http.RoundTripper
	scope string
	cache *etagCache
}

func newETagTransport(next http.RoundTripper, token string, cache *etagCache) *etagTransport {
	sum := sha256.Sum256([]byte(token))
	return &etagTransport{next: next, scope: hex.EncodeToString(sum[:8]), cache: cache}
}

// RoundTrip implements http.RoundTripper.
func (t *etagTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// A caller's own conditional or partial request must see GitHub's answer unchanged.
	if req.Method != http.MethodGet || req.Header.Get("If-None-Match") != "" || req.Header.Get("Range") != "" {
		return t.next.RoundTrip(req)
	}
	key := t.scope + "\x00" + req.Header.Get("Accept") + "\x00" + req.URL.String()
	cached := t.cache.get(key)
	if cached != nil {
		req = req.Clone(req.Context())
		req.Header.Set("If-None-Match", cached.etag)
	}
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotModified && cached != nil {
		return cached.response(resp), nil
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == "" {
		return resp, nil
	}
	return t.store(key, resp)
}

// store keeps resp's body for later revalidation; a body over etagEntryMax streams through uncached.
func (t *etagTransport) store(key string, resp *http.Response) (*http.Response, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, etagEntryMax+1))
	if err != nil {
		_ = resp.Body.Close()
		return nil, err
	}
	if len(body) > etagEntryMax {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
		return resp, nil
	}
	_ = resp.Body.Close()
	t.cache.put(&etagEntry{key: key, etag: resp.Header.Get("ETag"), header: resp.Header.Clone(), body: body})
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

// response rebuilds the cached 200 answer, taking the 304's fresh headers (rate limit, ETag, Date).
func (e *etagEntry) response(notModified *http.Response) *http.Response {
	_ = notModified.Body.Close()
	header := e.header.Clone()
	for k, v := range notModified.Header {
		if k != "Content-Length" {
			header[k] = v
		}
	}
	return &http.Response{
		Status:        "200 OK",
		StatusCode:    http.StatusOK,
		Proto:         notModified.Proto,
		ProtoMajor:    notModified.ProtoMajor,
		ProtoMinor:    notModified.ProtoMinor,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(e.body)),
		ContentLength: int64(len(e.body)),
		Request:       notModified.Request,
	}
}
