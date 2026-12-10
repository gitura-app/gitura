package app

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	pathpkg "path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/logger"
)

var avatarHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || !isAllowedMarkdownImageURL(req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// AssetProxy returns the handler of a's /__avatar and /__markdown-image proxies, built once per App so its image
// cache lasts; it is a function, not a method, so Wails doesn't bind it.
func AssetProxy(a *App) http.Handler {
	a.assetsOnce.Do(func() {
		images := newRepoImageCache()
		mux := http.NewServeMux()
		mux.HandleFunc("/__avatar", handleAvatarProxy)
		mux.HandleFunc("/__markdown-image", func(w http.ResponseWriter, r *http.Request) {
			a.handleMarkdownImageProxy(w, r, images)
		})
		a.assets = mux
	})
	return a.assets
}

func assetProxyMiddleware(app *App) func(http.Handler) http.Handler {
	handler := AssetProxy(app)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/__avatar" || r.URL.Path == "/__markdown-image" {
				handler.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func handleAvatarProxy(w http.ResponseWriter, r *http.Request) {
	u, ok := parseAvatarRequestURL(r)
	if !ok {
		http.Error(w, "invalid avatar request", http.StatusBadRequest)
		return
	}

	resp, ok := fetchAvatarResponse(w, r, u)
	if !ok {
		return
	}
	defer func() { _ = resp.Body.Close() }()

	copyAvatarHeaders(w, resp)
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, resp.Body); err != nil && !errors.Is(err, io.ErrClosedPipe) {
		http.Error(w, "failed to stream avatar", http.StatusBadGateway)
	}
}

func (a *App) handleMarkdownImageProxy(w http.ResponseWriter, r *http.Request, images *repoImageCache) {
	client := a.ghClient
	if u, ok := parseMarkdownImageRequestURL(r); ok {
		if !serveRepoImageURL(w, r, client, images, u) {
			logger.L.Debug("markdown image proxy remote", "url", u.String())
			streamRemoteMarkdownImage(w, r, u)
		}
		return
	}

	owner, repo, ref, path, ok := parseMarkdownImageRepoRequest(r)
	if !ok {
		http.Error(w, "invalid markdown image request", http.StatusBadRequest)
		return
	}
	if client == nil {
		http.Error(w, "github client unavailable", http.StatusServiceUnavailable)
		return
	}
	logger.L.Debug("markdown image proxy repo", "owner", owner, "repo", repo, "ref", ref, "path", path)
	img, err := images.load(r.Context(), client, repoImageKey{owner, repo, ref, path}, fetchRepoImage)
	switch {
	case err != nil:
		http.Error(w, "failed to fetch markdown image", http.StatusBadGateway)
	case img.notFound:
		http.Error(w, "markdown image not found", http.StatusNotFound)
	default:
		writeRepoImage(w, img)
	}
}

// serveRepoImageURL serves a repo file URL through the API, since private-repo file URLs 404
// without auth. Cached 404s make the per-split probing of slash-containing refs a one-time cost.
func serveRepoImageURL(w http.ResponseWriter, r *http.Request, client *github.Client, images *repoImageCache, u *url.URL) bool {
	owner, repo, candidates := repoFileFromURL(u)
	if client == nil || len(candidates) == 0 {
		return false
	}
	logger.L.Debug("markdown image proxy repo url", "url", u.String())
	for _, c := range candidates {
		img, err := images.load(r.Context(), client, repoImageKey{owner, repo, c.ref, c.path}, fetchRepoImageRaw)
		if err == nil && !img.notFound {
			writeRepoImage(w, img)
			return true
		}
	}
	return false
}

func streamRemoteMarkdownImage(w http.ResponseWriter, r *http.Request, u *url.URL) {
	resp, ok := fetchAvatarResponse(w, r, u)
	if !ok {
		return
	}
	defer func() { _ = resp.Body.Close() }()

	copyAvatarHeaders(w, resp)
	streamMarkdownImageBody(w, resp.Body)
}

const (
	repoImageCacheMaxBytes = 64 << 20
	repoImageMaxEntryBytes = 8 << 20
	// repoImageMaxBytes bounds the memory one image request buffers.
	repoImageMaxBytes  = 32 << 20
	repoImageBranchTTL = 10 * time.Minute
)

type repoImageKey struct{ owner, repo, ref, path string }

// repoImage is a resolved repo file, or a remembered 404 when notFound is set.
type repoImage struct {
	body        []byte
	contentType string
	notFound    bool
}

type repoImageCacheEntry struct {
	key     repoImageKey
	img     *repoImage
	size    int
	expires time.Time
}

type repoImageFetcher func(ctx context.Context, client *github.Client, k repoImageKey) (*repoImage, error)

// repoImageCache is a byte-bounded LRU of repo images so re-renders skip the GitHub API.
// ponytail: concurrent misses on one key each fetch; add singleflight if that shows up.
type repoImageCache struct {
	mu       sync.Mutex
	client   *github.Client
	order    *list.List
	entries  map[repoImageKey]*list.Element
	size     int
	maxBytes int
	ttl      time.Duration
	now      func() time.Time
}

func newRepoImageCache() *repoImageCache {
	return &repoImageCache{
		order:    list.New(),
		entries:  map[repoImageKey]*list.Element{},
		maxBytes: repoImageCacheMaxBytes,
		ttl:      repoImageBranchTTL,
		now:      time.Now,
	}
}

// load returns the cached image for k or fetches it; fetch errors (auth, 5xx, rate limit) are not cached.
func (c *repoImageCache) load(ctx context.Context, client *github.Client, k repoImageKey, fetch repoImageFetcher) (*repoImage, error) {
	if img, ok := c.get(client, k); ok {
		return img, nil
	}
	img, err := fetch(ctx, client, k)
	if err != nil {
		logger.L.Warn("markdown image fetch failed", "err", err, "owner", k.owner, "repo", k.repo, "ref", k.ref, "path", k.path)
		return nil, err
	}
	c.put(client, k, img)
	return img, nil
}

func (c *repoImageCache) get(client *github.Client, k repoImageKey) (*repoImage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetFor(client)
	el, ok := c.entries[k]
	if !ok {
		return nil, false
	}
	e := el.Value.(*repoImageCacheEntry)
	if !e.expires.IsZero() && !c.now().Before(e.expires) {
		c.remove(el)
		return nil, false
	}
	c.order.MoveToFront(el)
	return e.img, true
}

func (c *repoImageCache) put(client *github.Client, k repoImageKey, img *repoImage) {
	size := len(img.body) + len(k.owner) + len(k.repo) + len(k.ref) + len(k.path)
	if size > repoImageMaxEntryBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// A fetch that began before the account changed must not wipe the new account's entries.
	if c.client != client {
		return
	}
	if el, ok := c.entries[k]; ok {
		c.remove(el)
	}
	e := &repoImageCacheEntry{key: k, img: img, size: size}
	// A 404 can mean no access yet, so it expires even at a commit.
	if img.notFound || !isCommitSHA(k.ref) {
		e.expires = c.now().Add(c.ttl)
	}
	c.entries[k] = c.order.PushFront(e)
	c.size += size
	for c.size > c.maxBytes {
		c.remove(c.order.Back())
	}
}

// resetFor drops every entry when the signed-in client changes, so another account never sees
// private images or 404s cached for the previous one.
func (c *repoImageCache) resetFor(client *github.Client) {
	if c.client == client {
		return
	}
	c.client = client
	c.order.Init()
	clear(c.entries)
	c.size = 0
}

func (c *repoImageCache) remove(el *list.Element) {
	e := c.order.Remove(el).(*repoImageCacheEntry)
	delete(c.entries, e.key)
	c.size -= e.size
}

func isCommitSHA(ref string) bool {
	return len(ref) == 40 && strings.Trim(strings.ToLower(ref), "0123456789abcdef") == ""
}

func writeRepoImage(w http.ResponseWriter, img *repoImage) {
	w.Header().Set("Content-Type", img.contentType)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(img.body); err != nil {
		logger.L.Debug("markdown image write failed", "err", err)
	}
}

// fetchRepoImage falls back to the contents API only when the raw request fails for a reason
// other than 404, since every fallback reads the same contents endpoint.
func fetchRepoImage(ctx context.Context, client *github.Client, k repoImageKey) (*repoImage, error) {
	img, err := fetchRepoImageRaw(ctx, client, k)
	if err == nil {
		return img, nil
	}
	logger.L.Warn("markdown image raw api failed", "err", err, "owner", k.owner, "repo", k.repo, "ref", k.ref, "path", k.path)
	if img, err = fetchRepoImageContent(ctx, client, k); err == nil {
		return img, nil
	}
	logger.L.Warn("markdown image get contents failed", "err", err, "owner", k.owner, "repo", k.repo, "ref", k.ref, "path", k.path)
	return fetchRepoImageDownload(ctx, client, k)
}

func fetchRepoImageRaw(ctx context.Context, client *github.Client, k repoImageKey) (*repoImage, error) {
	rawPath := githubContentsRawPath(k.owner, k.repo, k.path, k.ref)
	req, err := client.NewRequest(ctx, http.MethodGet, rawPath, nil)
	if err != nil {
		return nil, fmt.Errorf("build raw api request %s: %w", rawPath, err)
	}
	req.Header.Set("Accept", "application/vnd.github.raw")

	resp, err := client.Client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("raw api request %s: %w", rawPath, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return readRepoImage(resp.Body, k.path)
	case http.StatusNotFound:
		return &repoImage{notFound: true}, nil
	default:
		return nil, fmt.Errorf("raw api request %s: status %d", rawPath, resp.StatusCode)
	}
}

func fetchRepoImageContent(ctx context.Context, client *github.Client, k repoImageKey) (*repoImage, error) {
	opts := &github.RepositoryContentGetOptions{Ref: k.ref}
	fileContent, _, _, err := client.Repositories.GetContents(ctx, k.owner, k.repo, k.path, opts)
	if err != nil {
		return nil, fmt.Errorf("get contents: %w", err)
	}
	if fileContent == nil {
		return nil, errors.New("get contents: path is a directory")
	}
	content, err := fileContent.GetContent()
	if err != nil {
		return nil, fmt.Errorf("decode contents: %w", err)
	}
	return &repoImage{body: []byte(content), contentType: repoImageContentType(k.path)}, nil
}

func fetchRepoImageDownload(ctx context.Context, client *github.Client, k repoImageKey) (*repoImage, error) {
	opts := &github.RepositoryContentGetOptions{Ref: k.ref}
	reader, resp, err := client.Repositories.DownloadContents(ctx, k.owner, k.repo, k.path, opts)
	if err != nil {
		return nil, fmt.Errorf("download contents: %w", err)
	}
	defer func() { _ = reader.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download contents: status %d", resp.StatusCode)
	}
	return readRepoImage(reader, k.path)
}

func readRepoImage(body io.Reader, path string) (*repoImage, error) {
	data, err := io.ReadAll(io.LimitReader(body, repoImageMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read markdown image body: %w", err)
	}
	if len(data) > repoImageMaxBytes {
		return nil, fmt.Errorf("markdown image %s is over %d bytes", path, repoImageMaxBytes)
	}
	return &repoImage{body: data, contentType: repoImageContentType(path)}, nil
}

// repoImageContentType goes by extension: API responses carry the API media type, not the file's.
func repoImageContentType(path string) string {
	if contentType := mime.TypeByExtension(filepath.Ext(path)); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}

func streamMarkdownImageBody(w http.ResponseWriter, body io.Reader) {
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, body); err != nil && !errors.Is(err, io.ErrClosedPipe) {
		http.Error(w, "failed to stream markdown image", http.StatusBadGateway)
	}
}

func parseAvatarRequestURL(r *http.Request) (*url.URL, bool) {
	if r.Method != http.MethodGet {
		return nil, false
	}

	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	if raw == "" {
		return nil, false
	}

	u, err := url.Parse(raw)
	if err != nil || !isAllowedAvatarURL(u) {
		return nil, false
	}
	return u, true
}

func parseMarkdownImageRequestURL(r *http.Request) (*url.URL, bool) {
	if r.Method != http.MethodGet {
		return nil, false
	}

	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	if raw == "" {
		return nil, false
	}

	u, err := url.Parse(raw)
	if err != nil || !isAllowedMarkdownImageURL(u) {
		return nil, false
	}
	return u, true
}

func parseMarkdownImageRepoRequest(r *http.Request) (string, string, string, string, bool) {
	if r.Method != http.MethodGet {
		return "", "", "", "", false
	}

	owner := strings.TrimSpace(r.URL.Query().Get("owner"))
	repo := strings.TrimSpace(r.URL.Query().Get("repo"))
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	path, ok := sanitizeMarkdownImagePath(rawPath)
	if owner == "" || repo == "" || ref == "" || !ok {
		return "", "", "", "", false
	}
	return owner, repo, ref, path, true
}

type repoFileRef struct{ ref, path string }

// repoFileFromURL recognizes github.com/{o}/{r}/raw/{ref}/{path},
// github.com/{o}/{r}/blob/{ref}/{path}?raw=true and raw.githubusercontent.com/{o}/{r}/{ref}/{path}.
// Refs may contain "/", so every ref/path split is returned, shortest ref first.
func repoFileFromURL(u *url.URL) (owner, repo string, candidates []repoFileRef) {
	segs, ok := unescapePathSegments(u)
	if ok {
		segs, ok = repoFileSegments(u, segs)
	}
	if !ok || segs[0] == "" || segs[1] == "" {
		return "", "", nil
	}
	return segs[0], segs[1], refPathCandidates(segs[2:])
}

// unescapePathSegments splits u's path into unescaped segments, rejecting ".." segments.
func unescapePathSegments(u *url.URL) ([]string, bool) {
	segs := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	for i, s := range segs {
		unescaped, err := url.PathUnescape(s)
		if err != nil || unescaped == ".." {
			return nil, false
		}
		segs[i] = unescaped
	}
	return segs, true
}

// repoFileSegments normalizes a supported host's segments to {owner}/{repo}/{ref...}/{path...}.
func repoFileSegments(u *url.URL, segs []string) ([]string, bool) {
	switch strings.ToLower(u.Hostname()) {
	case "github.com":
		if len(segs) < 5 {
			return nil, false
		}
		isRaw := segs[2] == "raw" || (segs[2] == "blob" && u.Query().Get("raw") == "true")
		if !isRaw {
			return nil, false
		}
		return append(segs[:2], segs[3:]...), true
	case "raw.githubusercontent.com":
		return segs, len(segs) >= 4
	default:
		return nil, false
	}
}

// refPathCandidates returns every ref/path split of rest, shortest ref first.
func refPathCandidates(rest []string) []repoFileRef {
	if len(rest) >= 4 && rest[0] == "refs" && (rest[1] == "heads" || rest[1] == "tags") {
		rest = rest[2:]
	}
	var candidates []repoFileRef
	for i := 1; i < len(rest); i++ {
		ref := strings.Join(rest[:i], "/")
		if path, ok := sanitizeMarkdownImagePath(strings.Join(rest[i:], "/")); ok && rest[0] != "" {
			candidates = append(candidates, repoFileRef{ref, path})
		}
	}
	return candidates
}

func sanitizeMarkdownImagePath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(raw, "/"))
	if trimmed == "" || strings.Contains(trimmed, `\`) {
		return "", false
	}
	cleaned := pathpkg.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

func githubContentsRawPath(owner, repo, path, ref string) string {
	escapedSegments := strings.Split(path, "/")
	for i := range escapedSegments {
		escapedSegments[i] = url.PathEscape(escapedSegments[i])
	}
	return fmt.Sprintf(
		"repos/%s/%s/contents/%s?ref=%s",
		url.PathEscape(owner),
		url.PathEscape(repo),
		strings.Join(escapedSegments, "/"),
		url.QueryEscape(ref),
	)
}

func fetchAvatarResponse(w http.ResponseWriter, r *http.Request, u *url.URL) (*http.Response, bool) {
	// #nosec G704 -- callers only pass URLs that passed isAllowedAvatarURL/isAllowedMarkdownImageURL.
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		http.Error(w, "failed to create upstream request", http.StatusBadGateway)
		return nil, false
	}
	req.Header.Set("User-Agent", "gitura")
	req.Header.Set("Accept", "image/*")

	resp, err := avatarHTTPClient.Do(req) // #nosec G704 -- allowlisted URL; redirects are re-checked by CheckRedirect.
	if err != nil {
		http.Error(w, "failed to fetch avatar", http.StatusBadGateway)
		return nil, false
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		http.Error(w, "upstream avatar request failed", http.StatusBadGateway)
		return nil, false
	}
	return resp, true
}

func copyAvatarHeaders(w http.ResponseWriter, resp *http.Response) {
	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if cacheControl := resp.Header.Get("Cache-Control"); cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
}

func isAllowedAvatarURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "avatars.githubusercontent.com" {
		return true
	}
	return strings.HasSuffix(host, ".githubusercontent.com")
}

func isAllowedMarkdownImageURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "github.com" || host == "raw.githubusercontent.com" || host == "media.githubusercontent.com" || host == "storage.googleapis.com" {
		return true
	}
	return strings.HasSuffix(host, ".githubusercontent.com")
}
