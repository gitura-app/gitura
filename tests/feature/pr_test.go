package feature_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/services"
	"app/tests"
)

// A server user's App has no GitHub client until the user signs in to GitHub, so the routes that need one answer
// "auth:" without calling GitHub.

func TestPR_ServerGuest_Returns401(t *testing.T) {
	c := tests.New(t)

	c.GetJSON("/ui/prs").AssertUnauthorized()
	c.GetJSON("/ui/pr/files").AssertUnauthorized()
	c.GetJSON("/__avatar?url=https://avatars.githubusercontent.com/u/1").AssertUnauthorized()
}

func TestPR_ServerList_ReportsSearchErrorsInTheResult(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")

	c.ActingAs(alice).GetJSON("/ui/prs?include_drafts=true").AssertOK().AssertJSONPath("error", "not authenticated")
	c.ActingAs(alice).GetJSON("/ui/prs/search?q=fix").AssertOK().AssertJSONPath("error", "not authenticated")
}

func TestPR_ServerLoadedPRRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.PostJSON("/ui/prs/o/r/1/load", nil).AssertUnauthorized().AssertJSONPath("message", "auth: not authenticated")
	alice.PostJSON("/ui/prs/o/r/x/load", nil).AssertNotFound()
	alice.GetJSON("/ui/pr/overview").AssertNotFound().AssertJSONPath("message", "notfound: no PR loaded; call LoadPR first")
	alice.GetJSON("/ui/pr/timeline").AssertUnauthorized()
	alice.PostJSON("/ui/pr/merge", map[string]string{"method": "squash"}).AssertUnauthorized()
	alice.PostJSON("/ui/pr/close", nil).AssertUnauthorized()
	alice.PostJSON("/ui/pr/comments/5/suggestion", map[string]string{"commit_message": "m"}).AssertUnauthorized()
}

func TestPR_ServerFileRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.GetJSON("/ui/pr/files").AssertUnauthorized()
	alice.GetJSON("/ui/pr/files/viewed").AssertUnauthorized()
	alice.PostJSON("/ui/pr/files/viewed", map[string]any{"path": "a.go", "viewed": true}).AssertUnauthorized()
	alice.GetJSON("/ui/pr/files/head?path=a.go").AssertUnauthorized()
	alice.GetJSON("/ui/pr/files/diff?path=a.go&pointer=false").AssertUnauthorized()
}

func TestPR_ServerThreadRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.GetJSON("/ui/pr/threads?include_resolved=true").AssertNotFound().AssertJSONPath("message", "notfound: no PR loaded; call LoadPR first")
	alice.PostJSON("/ui/pr/threads/reload", nil).AssertUnauthorized()
	alice.PostJSON("/ui/pr/threads/7/replies", map[string]string{"body": ""}).AssertUnprocessable()
	alice.PostJSON("/ui/pr/threads/x/replies", map[string]string{"body": "hi"}).AssertNotFound()
	alice.PostJSON("/ui/pr/threads/7/resolve", nil).AssertUnauthorized()
	alice.PostJSON("/ui/pr/threads/7/unresolve", nil).AssertUnauthorized()
	alice.PutJSON("/ui/pr/bodies/issue_comment/7", map[string]string{"expected": "a", "next": "b"}).AssertUnauthorized()
	alice.DeleteJSON("/ui/pr/bodies/issue_comment/7").AssertUnauthorized()
}

func TestPR_ServerReviewRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.PostJSON("/ui/pr/review/sync", nil).AssertUnauthorized()
	alice.PostJSON("/ui/pr/review/drafts", map[string]any{"path": "a.go", "line": 1, "side": "RIGHT", "body": "x"}).AssertUnauthorized()
	alice.PutJSON("/ui/pr/review/drafts/0", map[string]string{"expected": "x", "body": "y"}).AssertStatus(409)
	alice.DeleteJSON("/ui/pr/review/drafts/0", map[string]string{"expected": "x"}).AssertStatus(409)
	alice.PostJSON("/ui/pr/comments", map[string]any{"path": "a.go", "line": 1, "side": "RIGHT", "body": "x"}).AssertUnauthorized()
	alice.PostJSON("/ui/pr/review/submit", map[string]string{"verdict": "COMMENT"}).AssertUnauthorized()
	alice.DeleteJSON("/ui/pr/review").AssertNoContent()
	alice.GetJSON("/ui/pr/review/submodules?retry=true").AssertUnauthorized()
}

func TestPR_ServerAssetProxies_KeepTheirURLGuards(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.Get("/__avatar").AssertBadRequest()
	alice.Get("/__avatar?url=http://127.0.0.1/secret").AssertBadRequest()
	alice.Get("/__markdown-image?url=http://169.254.169.254/latest").AssertBadRequest()
	alice.Get("/__markdown-image?owner=o&repo=r&ref=main&path=a.png").AssertStatus(503)
}

func TestPRLocalPath_TwoServerUsers_ReachOnlyTheirOwn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := tests.New(t)
	ws := services.From(c.Context()).Workspaces
	alice, bob := ws.For(githubUser(t, c, 1, "alice")), ws.For(githubUser(t, c, 2, "bob"))

	require.NoError(t, alice.SetPRLocalPath("o", "r", 1, "/src/r"))

	got, err := alice.GetPRLocalPath("o", "r", 1)
	require.NoError(t, err)
	assert.Equal(t, "/src/r", got)
	got, err = bob.GetPRLocalPath("o", "r", 1)
	require.NoError(t, err)
	assert.Empty(t, got, "bob sees no path alice set")
}
