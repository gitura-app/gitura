package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"app/internal/ghapi"
	"app/internal/model"
	"app/internal/testdb"
)

const subPatch = "@@ -1,3 +1,4 @@\n a\n+b\n c\n d"

// flatTree is the tree of a commit holding regular files a.txt, b.txt, x.txt and y.txt and submodule deps/core.
const flatTree = `{"tree":[{"path":"a.txt","type":"blob","mode":"100644"},{"path":"b.txt","type":"blob","mode":"100644"},
	{"path":"deps/core","type":"commit","mode":"160000"},{"path":"x.txt","type":"blob","mode":"100644"},{"path":"y.txt","type":"blob","mode":"100644"}]}`

// subApp is an App on PR o/r#1 that bumps submodule lib (so/sr), whose open PR #5 changes a.txt but not b.txt.
// Reading a pull request again finds it still open at "new"; subAppRaw leaves that to h.
func subApp(t *testing.T, h http.HandlerFunc) *Session {
	t.Helper()
	return subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && openPRPath.MatchString(r.URL.Path) {
			_, _ = w.Write([]byte(`{"state":"open","head":{"sha":"new"}}`))
			return
		}
		h(w, r)
	})
}

var openPRPath = regexp.MustCompile(`^/repos/[^/]+/[^/]+/pulls/\d+$`)

func subAppRaw(t *testing.T, h http.HandlerFunc) *Session {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	ctx, user := testdb.Context(t)
	app := signIn(&Session{
		ctx: ctx, user: user, prOwner: "o", prRepo: "r", prNumber: 1,
		prCache:       &model.PullRequestSummary{HeadSHA: "sha"},
		prSubmodules:  map[string]*prSubmodule{},
		prSubmoduleOf: map[*github.CommitFile]*prSubmodule{},
		subViewed:     map[fileID]string{},
	}, client, "me")
	addSub(app, "lib", "so", "sr", 5)
	return app
}

// signIn gives s the dependencies of a workspace signed in to client, nil for none, as login; see viewerOf.
func signIn(s *Session, client *github.Client, login string) *Session {
	s.ghClient = func() *github.Client { return client }
	s.gitHubHTTP = func() *http.Client { return ghapi.NewHTTPClientFrom(oauth2.StaticTokenSource(&oauth2.Token{}), "") }
	s.viewerLogin = viewerOf(s, client, login)
	s.ignoredLogins = func() map[string]struct{} { return map[string]struct{}{} }
	s.emit = func(string, ...any) {}
	s.caches = &caches{}
	return s
}

// viewerOf returns login, or with login "" the login client reads once, as the workspace's viewer login does.
func viewerOf(s *Session, client *github.Client, login string) func() (string, error) {
	return func() (string, error) {
		if login == "" {
			u, _, err := client.Users.Get(s.ctx, "")
			if err != nil {
				return "", fmt.Errorf("github: get authenticated user: %w", err)
			}
			login = u.GetLogin()
		}
		return login, nil
	}
}

// addSub adds to app a bump of submodule path (owner/repo) whose open PR number changes a.txt but not b.txt.
func addSub(app *Session, path, owner, repo string, number int) {
	sub := &prSubmodule{
		SubmoduleChanges: ghapi.SubmoduleChanges{Owner: owner, Repo: repo, Files: []*github.CommitFile{
			{Filename: new(path + "/a.txt"), Patch: new(subPatch)},
			{Filename: new(path + "/b.txt"), Patch: new("@@ -1 +1 @@\n-x\n+y")},
		}},
		path: path, to: "new",
		pr:      &github.PullRequest{Number: new(number), Head: &github.PullRequestBranch{SHA: new("new")}},
		prFiles: map[string][]*github.CommitFile{"a.txt": {{Filename: new("a.txt"), Patch: new(subPatch)}}},
	}
	app.prFilesCache = append(app.prFilesCache, sub.Files...)
	app.prSubmodules[path] = sub
	for _, f := range sub.Files {
		app.prSubmoduleOf[f] = sub
	}
}

// fakeGraphQL sends the app's requests to api.github.com, the GraphQL endpoint, to h until the test ends. The
// default transport stays an *http.Transport, which the Laravel application clones.
func fakeGraphQL(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	orig := http.DefaultTransport
	tr := orig.(*http.Transport).Clone()
	addr := srv.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, to string) (net.Conn, error) {
		if to == "api.github.com:443" {
			to = addr
		}
		var d net.Dialer
		return d.DialContext(ctx, network, to)
	}
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	// The test server's certificate names example.com.
	tr.TLSClientConfig.ServerName = "example.com"
	http.DefaultTransport = tr
	t.Cleanup(func() { http.DefaultTransport = orig })
}

func subDrafts() []model.DraftCommentDTO {
	return []model.DraftCommentDTO{
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "in PR diff"},
		{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "not in PR"},
	}
}

func TestLoadSubmodule_PRLookupFails_MarksPRUnknownAndExplicitRetryBypassesBackoff(t *testing.T) {
	lookupFails := true
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			if lookupFails {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`[{"number":5,"state":"open","head":{"sha":"new"},"user":{"login":"me"}}]`))
		case "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"@@ -1 +1 @@\n-x\n+y"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	s := app.loadSubmodule(nil, "lib", "old", "new")
	app.prSubmodules = map[string]*prSubmodule{"lib": s}
	pointer := &github.CommitFile{Filename: new("lib"), Patch: new("@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new")}
	assert.True(t, app.prFileDTO(pointer).SubmodulePRUnknown)
	app.pendingComments = []model.DraftCommentDTO{{Submodule: "lib", Bump: "old..new", Path: "lib/a.txt", Line: 1, Side: "RIGHT", Body: "x"}}

	got, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", Folded: 1, PRUnknown: true}}, got)

	lookupFails = false
	got, err = app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.True(t, got[0].PRUnknown, "an automatic reload waits out the backoff")
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"files":{"nodes":[{"path":"a.txt","viewerViewedState":"VIEWED"}],"pageInfo":{"hasNextPage":false}}}}}}`))
	})
	app.viewedFiles = map[fileID]bool{}
	got, err = app.SubmoduleDrafts(true)
	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", PR: "so/sr#5", ToPR: 1, OwnPR: true}}, got)
	ptr := app.prFileDTO(pointer)
	assert.Equal(t, "so/sr#5", ptr.SubmodulePR)
	assert.False(t, ptr.SubmodulePRUnknown)
	assert.True(t, app.viewedFiles[fileID{"lib", "lib/a.txt", false}], "the found PR's viewed marks are loaded")
}

func TestSubmoduleDraftsAndSetFileViewed_NoPRFoundOverAMinuteAgo_LookUpAgainAndFindTheNewPR(t *testing.T) {
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"data":{}}`)) })
	for _, call := range []string{"SubmoduleDrafts", "SetFileViewed"} {
		t.Run(call, func(t *testing.T) {
			lookups := 0
			app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/so/sr/commits/new/pulls":
					lookups++
					_, _ = w.Write([]byte(`[{"number":5,"node_id":"PR_5","state":"open","head":{"sha":"new"}}]`))
				case "/repos/so/sr/pulls/5/files":
					_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"@@ -1 +1 @@\n-x\n+y"}]`))
				default:
					w.WriteHeader(http.StatusTeapot)
				}
			})
			s := app.prSubmodules["lib"]
			s.pr, s.prFiles, s.checkedAt = nil, nil, time.Now()
			app.pendingComments = subDrafts()
			look := func() bool {
				t.Helper()
				if call == "SetFileViewed" {
					rerouted, err := app.SetFileViewed("lib", "lib/a.txt", false, true)
					require.NoError(t, err)
					return rerouted
				}
				got, err := app.SubmoduleDrafts(false)
				require.NoError(t, err)
				return got[0].PR != ""
			}

			assert.False(t, look(), "a fresh negative lookup is trusted")
			assert.Equal(t, 0, lookups)
			s.checkedAt = time.Now().Add(-2 * time.Minute)
			assert.True(t, look())
			assert.Equal(t, 1, lookups)
			assert.Equal(t, "so/sr#5", s.prName())
		})
	}
}

// addedSubApp is an App whose PR turns tracked directory lib/ into a submodule (so/sr at "new"):
// the parent PR removes lib/a.txt, and the submodule's tree holds a.txt and b.txt.
func addedSubApp(t *testing.T) *Session {
	t.Helper()
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[
				{"filename":"lib","status":"added","patch":"@@ -0,0 +1 @@\n+Subproject commit new"},
				{"filename":"lib/a.txt","status":"removed","deletions":1,"changes":1,"patch":"@@ -1 +0,0 @@\n-x"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/new":
			_, _ = w.Write([]byte(`{"tree":[{"path":"a.txt","type":"blob","sha":"a1"},{"path":"b.txt","type":"blob","sha":"b1"}]}`))
		case "/repos/so/sr/git/blobs/b1":
			_, _ = w.Write([]byte("one\ntwo\n"))
		case "/repos/so/sr/git/blobs/a1":
			_, _ = w.Write([]byte("1\n2\n3\n"))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
	return app
}

func TestGetPRFiles_AddedSubmoduleOverTrackedDir_ListsBothFilesAtSharedPathWithOwnDiffsAndDrafts(t *testing.T) {
	app := addedSubApp(t)

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	var names []string
	for _, f := range files {
		names = append(names, f.Filename+" "+f.Status+" "+f.Submodule)
	}
	assert.Equal(t, []string{"lib submodule lib", "lib/a.txt added lib", "lib/b.txt added lib", "lib/a.txt removed "}, names)
	assert.Empty(t, files[0].SubmoduleUnavailable)
	assert.True(t, files[2].ViewedLocal)
	assert.True(t, files[2].LinesUnknown)
	assert.False(t, files[3].LinesUnknown)

	sub, err := app.GetFileDiff("lib", "lib/a.txt", false)
	require.NoError(t, err)
	assert.Equal(t, []int{3, 0}, []int{sub.TotalAdditions, sub.TotalDeletions}, "the submodule's a.txt, its content loaded")
	parent, err := app.GetFileDiff("", "lib/a.txt", false)
	require.NoError(t, err)
	assert.Equal(t, []int{0, 1}, []int{parent.TotalAdditions, parent.TotalDeletions}, "the parent's removed lib/a.txt")
	d, err := app.GetFileDiff("lib", "lib/b.txt", false)
	require.NoError(t, err)
	assert.Equal(t, 2, d.TotalAdditions)
	files, err = app.GetPRFiles()
	require.NoError(t, err)
	assert.False(t, files[2].LinesUnknown)
	assert.Equal(t, 2, files[2].Additions)

	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "lib/a.txt", Line: 1, Side: "LEFT", Body: "parent file"})
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 1, Side: "RIGHT", Body: "submodule file"})
	require.NoError(t, err)
	assert.Equal(t, []string{"", "lib"}, []string{app.pendingComments[0].Submodule, app.pendingComments[1].Submodule})
}

func TestGetPRFiles_TextFileWhosePatchReadsAsPointerChange_StaysARegularFile(t *testing.T) {
	look := "@@ -0,0 +1 @@\n+Subproject commit 1234567890"
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[
				{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"},
				{"filename":"x.txt","status":"added","patch":"` + strings.ReplaceAll(look, "\n", `\n`) + `"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/o/r/contents/x.txt", "/repos/so/sr/contents/y.txt":
			_, _ = w.Write([]byte(`{"type":"file"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"y.txt","status":"added","patch":"` + strings.ReplaceAll(look, "\n", `\n`) + `"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	var rows []string
	for _, f := range files {
		rows = append(rows, f.Filename+" "+f.Status+" "+f.Repo+" "+f.SubmoduleUnavailable)
	}
	assert.Equal(t, []string{"lib submodule  ", "lib/y.txt added lib ", "x.txt added  "}, rows)
	assert.Len(t, app.prSubmodules, 1, "neither x.txt nor lib/y.txt is a submodule")

	_, err = app.GetFileDiff("", "x.txt", false)
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "x.txt", Line: 1, Side: "RIGHT", Body: "parent"})
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Submodule: "lib", Path: "lib/y.txt", Line: 1, Side: "RIGHT", Body: "nested"})
	require.NoError(t, err)
	assert.False(t, app.restoredOnPointer(model.DraftCommentDTO{Path: "x.txt", Line: 1, Side: "RIGHT"}))
}

func TestGetPRFiles_SubmoduleFilesFailedToLoad_RetriedOnlyOnceBackoffPassed(t *testing.T) {
	compareFails, compares := true, 0
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			compares++
			if compareFails {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "failed to load", files[0].SubmoduleUnavailable)

	compareFails = false
	files, err = app.GetPRFiles()
	require.NoError(t, err)
	require.Len(t, files, 1, "not retried within the backoff")
	assert.Equal(t, 1, compares)

	app.prSubmodules["lib"].retryAt = time.Time{}
	files, err = app.GetPRFiles()
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Empty(t, files[0].SubmoduleUnavailable)
	assert.Equal(t, "lib/a.txt", files[1].Filename)
}

const binFile = `{"status":"ahead","files":[{"filename":"c.bin","status":"modified","changes":1,"sha":"binO"}]}`

func TestGetPRFiles_AddedSubmoduleHoldingASubmodule_ExpandsItAsAddedNested(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"added","patch":"@@ -0,0 +1 @@\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/new":
			_, _ = w.Write([]byte(`{"tree":[{"path":"a.txt","type":"blob","mode":"100644","sha":"a1"},{"path":"deps","type":"tree"},
				{"path":"deps/core","type":"commit","mode":"160000","sha":"cnew"}]}`))
		case "/repos/so/sr/contents/deps/core":
			assert.Equal(t, "new", r.URL.Query().Get("ref"))
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/no/nr/tree/cnew"}`))
		case "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(`{"tree":[{"path":"x.txt","type":"blob","mode":"100644","sha":"x1"}]}`))
		case "/repos/so/sr/commits/new/pulls", "/repos/no/nr/commits/cnew/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	var rows []string
	for _, f := range files {
		rows = append(rows, f.Filename+" "+f.Status+" "+f.Repo+" "+f.SubmoduleRange)
	}
	assert.Equal(t, []string{
		"lib submodule  0000000..new",
		"lib/a.txt added lib ",
		"lib/deps/core submodule lib 0000000..cnew",
		"lib/deps/core/x.txt added lib/deps/core ",
	}, rows)
}

func TestLoadSubmodule_RemovedSubmodule_ResolvesItAtMergeBaseAndListsOldTree(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/compare/main...sha":
			_, _ = w.Write([]byte(`{"merge_base_commit":{"sha":"mb"},"base_commit":{"sha":"tip"}}`))
		case r.URL.Path == "/repos/o/r/contents/lib" && r.URL.Query().Get("ref") == "mb":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/old"}`))
		case r.URL.Path == "/repos/so/sr/git/trees/old":
			_, _ = w.Write([]byte(`{"tree":[{"path":"a.txt","type":"blob","sha":"a1"}]}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})

	app.prCache.BaseBranch = "main"

	s := app.loadSubmodule(nil, "lib", "old", "")
	require.Len(t, s.Files, 1)
	assert.Equal(t, "removed", s.Files[0].GetStatus())
	assert.Equal(t, "old", s.TreeRef)
	assert.Nil(t, s.pr)
}

func TestGetPRFilesAndSubmoduleDrafts_CalledConcurrentlyOnEmptyCache_LoadOnce(t *testing.T) {
	var loads atomic.Int32
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			loads.Add(1)
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
	app.pendingComments = []model.DraftCommentDTO{{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 1, Side: "RIGHT", Body: "x"}}

	var wg sync.WaitGroup
	errs := make(chan error, 30)
	for range 10 {
		wg.Go(func() {
			_, err := app.GetPRFiles()
			errs <- err
		})
		wg.Go(func() {
			_, err := app.SubmoduleDrafts(false)
			errs <- err
		})
		wg.Go(func() {
			_, err := app.GetFileDiff("lib", "lib/a.txt", false)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), loads.Load())
}

func TestGetPRFiles_SubmodulePRLookupFailed_RetriedAndMovesAppMarksToFoundPR(t *testing.T) {
	lookupFails := true
	var marked []string
	fakeGraphQL(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string
			Variables map[string]any
		}
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&req)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if strings.Contains(req.Query, "markFileAsViewed") {
			marked = append(marked, fmt.Sprint(req.Variables["id"], " ", req.Variables["path"]))
		}
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"},{"filename":"b.txt","status":"modified","patch":"@@ -1 +1 @@\n-p\n+q"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			if lookupFails {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`[{"number":5,"node_id":"PR_5","state":"open","head":{"sha":"new"}}]`))
		case "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"@@ -1 +1 @@\n-x\n+y"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
	_, err := app.GetPRFiles()
	require.NoError(t, err)
	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/a.txt", false, true)))
	require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/b.txt", false, true)))

	lookupFails = false
	app.prSubmodules["lib"].retryAt = time.Time{} // the backoff has passed
	files, err := app.GetPRFiles()
	require.NoError(t, err)

	assert.Equal(t, "so/sr#5", files[0].SubmodulePR)
	assert.Equal(t, []string{"PR_5 a.txt"}, marked)
	rows, err := app.listSubViewed()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "lib/b.txt", rows[0].Path, "b.txt is not in the PR, so its mark stays in the app")
	assert.False(t, files[1].ViewedLocal)
	assert.True(t, files[2].Viewed)
}

// viewedErr is SetFileViewed's error, for tests that don't check whether the mark was rerouted.
func viewedErr(_ bool, err error) error { return err }

// shown is req as the submit dialog sends it: each choice carries the routing SubmoduleDrafts reported, and a
// submodule with drafts but no choice in req gets a fold one.
func shown(t *testing.T, app *Session, req model.ReviewSubmitRequest) model.ReviewSubmitRequest {
	t.Helper()
	app.prMu.Lock()
	defer app.prMu.Unlock()
	require.NoError(t, app.loadPRFiles())
	routes := app.draftRoutes()
	// A choice for a path the PR doesn't bump stays, for the validation it fails.
	choices := slices.DeleteFunc(slices.Clone(req.Submodules), func(c model.SubmoduleReviewChoice) bool {
		return app.prSubmodules[c.Path] != nil || app.hasSubmoduleDrafts(c.Path)
	})
	for path, r := range routes {
		c := choiceFor(req.Submodules, path)
		c.PR, c.ToPR, c.Folded = r.pr, r.toPR, r.folded
		choices = append(choices, c)
	}
	req.Submodules = choices
	return req
}

func TestGetPRFiles_BumpComparesANestedGitlinkBump_ExpandsItAsItsOwnSubmodule(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new", "/repos/no/nr/git/trees/cold", "/repos/no/nr/git/trees/cnew":
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"},
				{"filename":"deps/core","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit cold\n+Subproject commit cnew"}]}`))
		case "/repos/so/sr/contents/deps/core":
			assert.Equal(t, "new", r.URL.Query().Get("ref"), "resolved in the outer submodule at its new commit")
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/no/nr/tree/cnew"}`))
		case "/repos/no/nr/compare/cold...cnew":
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"x.txt","status":"modified","patch":"@@ -1 +1 @@\n-p\n+q"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		case "/repos/no/nr/commits/cnew/pulls":
			_, _ = w.Write([]byte(`[{"number":7,"state":"open","head":{"sha":"cnew"},"html_url":"https://github.com/no/nr/pull/7"}]`))
		case "/repos/no/nr/pulls/7/files":
			_, _ = w.Write([]byte(`[{"filename":"x.txt","patch":"@@ -1 +1 @@\n-p\n+q"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	var rows []string
	for _, f := range files {
		rows = append(rows, f.Filename+" "+f.Status+" "+f.Repo+" "+f.Submodule+" "+f.SubmodulePR)
	}
	assert.Equal(t, []string{
		"lib submodule  lib ",
		"lib/a.txt modified lib lib ",
		"lib/deps/core submodule lib lib/deps/core no/nr#7",
		"lib/deps/core/x.txt modified lib/deps/core lib/deps/core ",
	}, rows)
	d, err := app.GetFileDiff("lib", "lib/deps/core", true)
	require.NoError(t, err, "the nested pointer row is a file of the submodule holding it")
	assert.NotEmpty(t, d.Hunks)

	_, err = app.AddDraftComment(model.DraftCommentDTO{Submodule: "lib/deps/core", Range: "cold..cnew", Path: "lib/deps/core/x.txt", Line: 1, Side: "RIGHT", Body: "inner"})
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Submodule: "lib", Path: "lib/deps/core", Pointer: true, Line: 1, Side: "RIGHT", Body: "on the nested pointer"})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib/deps/core", "lib"}, []string{app.pendingComments[0].Submodule, app.pendingComments[1].Submodule})
	drafts, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{
		{Path: "lib/deps/core", PR: "no/nr#7", PRURL: "https://github.com/no/nr/pull/7", ToPR: 1},
		{Path: "lib", Folded: 1},
	}, drafts)
}

func TestGetPRFiles_RemovesOwnSubmoduleUnderAddedOne_PointerStaysInParentRepo(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[
				{"filename":"lib","status":"added","patch":"@@ -0,0 +1 @@\n+Subproject commit new"},
				{"filename":"lib/vendor","status":"removed","patch":"@@ -1 +0,0 @@\n-Subproject commit vold"}]`))
		case r.URL.Path == "/repos/o/r/compare/main...sha":
			_, _ = w.Write([]byte(`{"merge_base_commit":{"sha":"mb"}}`))
		case r.URL.Path == "/repos/o/r/contents/lib":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case r.URL.Path == "/repos/o/r/contents/lib/vendor" && r.URL.Query().Get("ref") == "mb":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/vo/vr/tree/vold"}`))
		case r.URL.Path == "/repos/so/sr/git/trees/new":
			_, _ = w.Write([]byte(`{"tree":[{"path":"a.txt","type":"blob","sha":"a1"}]}`))
		case r.URL.Path == "/repos/vo/vr/git/trees/vold":
			_, _ = w.Write([]byte(`{"tree":[{"path":"v.txt","type":"blob","sha":"v1"}]}`))
		case r.URL.Path == "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prCache.BaseBranch = "main"
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	var rows []string
	for _, f := range files {
		rows = append(rows, f.Filename+" "+f.Status+" "+f.Repo)
	}
	assert.Equal(t, []string{"lib submodule ", "lib/a.txt added lib", "lib/vendor submodule ", "lib/vendor/v.txt removed lib/vendor"}, rows)
	_, err = app.GetFileDiff("", "lib/vendor", true)
	require.NoError(t, err)
	_, err = app.GetFileDiff("lib", "lib/vendor", true)
	require.ErrorContains(t, err, "notfound:", "lib doesn't hold vendor")
}

func TestGetPRFiles_SubmoduleReplacedByFileAtItsPath_ListsBothWithOwnDiffsSharingGitHubsMark(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[
				{"filename":"lib","status":"removed","deletions":1,"patch":"@@ -1 +0,0 @@\n-Subproject commit old"},
				{"filename":"lib","status":"added","additions":1,"patch":"@@ -0,0 +1 @@\n+text"}]`))
		case r.URL.Path == "/repos/o/r/compare/main...sha":
			_, _ = w.Write([]byte(`{"merge_base_commit":{"sha":"mb"}}`))
		case r.URL.Path == "/repos/o/r/contents/lib" && r.URL.Query().Get("ref") == "mb":
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/old"}`))
		case r.URL.Path == "/repos/so/sr/git/trees/old":
			_, _ = w.Write([]byte(`{"tree":[{"path":"a.txt","type":"blob","sha":"a1"}]}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prCache.BaseBranch = "main"
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	files, err := app.GetPRFiles()
	require.NoError(t, err)
	var rows []string
	for _, f := range files {
		rows = append(rows, f.Filename+" "+f.Status+" "+f.Repo)
	}
	assert.Equal(t, []string{"lib submodule ", "lib/a.txt removed lib", "lib added "}, rows)

	pointer, err := app.GetFileDiff("", "lib", true)
	require.NoError(t, err)
	file, err := app.GetFileDiff("", "lib", false)
	require.NoError(t, err)
	assert.Equal(t, []int{0, 1}, []int{pointer.TotalAdditions, pointer.TotalDeletions})
	assert.Equal(t, []int{1, 0}, []int{file.TotalAdditions, file.TotalDeletions})

	app.viewedFiles = map[fileID]bool{{path: "lib"}: true}
	viewed, err := app.GetViewedFiles()
	require.NoError(t, err)
	assert.Equal(t, []model.FileKeyDTO{{Path: "lib", Pointer: true}, {Path: "lib"}}, viewed.Files, "GitHub keeps one mark per path")
}

const (
	twinPointerPatch = "@@ -1 +1 @@\n-Subproject commit va\n+Subproject commit vb"
	twinFilePatch    = "@@ -0,0 +1,3 @@\n+x\n+y\n+z"
)

// twinApp is subApp with lib's bump turning nested submodule vendor into a file there, and so/sr#5 listing prFiles.
func twinApp(t *testing.T, prFiles []*github.CommitFile) *Session {
	t.Helper()
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	lib := app.prSubmodules["lib"]
	lib.Files = []*github.CommitFile{
		{Filename: new("lib/vendor"), Status: new("modified"), Patch: new(twinPointerPatch)},
		{Filename: new("lib/vendor"), Status: new("added"), Patch: new(twinFilePatch)},
	}
	lib.setPR(lib.pr, prFiles)
	lib.checkedAt = time.Now()
	app.prSubmodules["lib/vendor"] = &prSubmodule{in: lib, path: "lib/vendor", from: "va", to: "vb"}
	app.prFilesCache, app.prSubmoduleOf = lib.Files, map[*github.CommitFile]*prSubmodule{}
	for _, f := range lib.Files {
		app.prSubmoduleOf[f] = lib
	}
	return app
}

func TestGetFileDiffAndSetFileViewed_NestedPointerAndFileShareAPath_EachReachesItsOwnRow(t *testing.T) {
	app := twinApp(t, nil)

	ptr, err := app.GetFileDiff("lib", "lib/vendor", true)
	require.NoError(t, err)
	file, err := app.GetFileDiff("lib", "lib/vendor", false)
	require.NoError(t, err)
	assert.Equal(t, []string{"@@ -1 +1 @@", "@@ -0,0 +1,3 @@"}, []string{ptr.Hunks[0].Header, file.Hunks[0].Header})

	for _, pointer := range []bool{true, false} {
		require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/vendor", pointer, true)))
		require.NoError(t, viewedErr(app.SetFileViewed("lib", "lib/vendor", !pointer, false)))
		files, err := app.GetPRFiles()
		require.NoError(t, err)
		viewed := map[string]bool{}
		for _, f := range files {
			viewed[f.Status] = f.Viewed
		}
		assert.Equal(t, map[string]bool{"submodule": pointer, "added": !pointer}, viewed)
	}
}

func TestLoadPRFiles_SameBumpAfterLoadPR_FetchesItsChangesOnce(t *testing.T) {
	var fetches atomic.Int32
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[{"filename":"lib","status":"modified","patch":"@@ -1 +1 @@\n-Subproject commit old\n+Subproject commit new"}]`))
		case "/repos/o/r/contents/lib":
			fetches.Add(1)
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
		case "/repos/so/sr/git/trees/old", "/repos/so/sr/git/trees/new":
			fetches.Add(1)
			_, _ = w.Write([]byte(flatTree))
		case "/repos/so/sr/compare/old...new":
			fetches.Add(1)
			_, _ = w.Write([]byte(`{"status":"ahead","files":[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+y"}]}`))
		case "/repos/so/sr/commits/new/pulls":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil
	first, err := app.GetPRFiles()
	require.NoError(t, err)
	n := fetches.Load()
	require.Positive(t, n)
	app.prFilesCache, app.prSubmodules, app.prSubmoduleOf = nil, nil, nil

	again, err := app.GetPRFiles()

	require.NoError(t, err)
	assert.Equal(t, n, fetches.Load())
	assert.Equal(t, first, again)
	other, err := github.NewClient()
	require.NoError(t, err)
	_, ok := app.caches.subChanges.get(other, subChangesKey{"o", "r", app.prCache.HeadSHA, "lib", "old", "new"})
	assert.False(t, ok, "another account fetches for itself")
}

func TestBackOff_RepeatedFailures_DoublesUpToTheCap(t *testing.T) {
	s := &prSubmodule{}
	var got []time.Duration
	for range 7 {
		s.backOff(errors.New("boom"))
		got = append(got, time.Until(s.retryAt).Round(time.Second))
	}
	assert.Equal(t, []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 10 * time.Minute, 10 * time.Minute}, got)
}

func TestBackOff_RateLimited_WaitsUntilTheLimitLifts(t *testing.T) {
	reset := time.Now().Add(time.Hour)
	s := &prSubmodule{}
	s.backOff(fmt.Errorf("github: compare: %w", &github.RateLimitError{Rate: github.Rate{Reset: github.Timestamp{Time: reset}}}))
	assert.Equal(t, reset, s.retryAt)

	s.backOff(&github.AbuseRateLimitError{RetryAfter: new(20 * time.Minute)})
	assert.Equal(t, 20*time.Minute, time.Until(s.retryAt).Round(time.Minute))
}

func TestReloadSubmodule_FailsAgain_KeepsCountingFailures(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r/contents/lib" {
			_, _ = w.Write([]byte(`{"type":"submodule","html_url":"https://github.com/so/sr/tree/new"}`))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	})
	app.prSubmodules["lib"] = &prSubmodule{path: "lib", from: "old", to: "new", failed: true, failures: 2}

	loaded := app.reloadSubmodule(app.prSubmodules["lib"])

	require.Len(t, loaded, 1)
	assert.True(t, loaded[0].failed)
	assert.Equal(t, 3, loaded[0].failures)
	assert.Equal(t, 2*time.Minute, time.Until(loaded[0].retryAt).Round(time.Second))
}
