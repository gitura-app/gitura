package feature_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/auth/social"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/gitlocal"
	"app/internal/testgithub"
	"app/models"
	"app/services"
	"app/tests"
)

// A server user's App has no GitHub client until the user signs in to GitHub, so the routes that need one answer
// "auth:" without calling GitHub.

const pr = "/ui/prs/o/r/1"

// tokenUser returns a user signed in to GitHub with token.
func tokenUser(t *testing.T, c *laraveltest.Client, id int64, token string) *models.User {
	t.Helper()
	u := githubUser(t, c, id, token)
	require.NoError(t, models.SaveGitHubToken(c.Context(), u.ID, &social.Token{Access: token}))
	saved, err := model.Find[models.User](c.Context(), u.ID)
	require.NoError(t, err)
	return &saved
}

func draft(body string) map[string]any {
	return map[string]any{"path": "a.txt", "line": 1, "side": "RIGHT", "body": body}
}

func TestPR_ServerGuest_Returns401(t *testing.T) {
	c := tests.New(t)

	for _, path := range []string{
		"/ui/prs", "/ui/prs/search?q=fix", pr + "/overview", pr + "/timeline", pr + "/stack", pr + "/files", pr + "/files/viewed",
		pr + "/files/head?path=a.go", pr + "/files/diff?path=a.go", pr + "/threads", pr + "/review/submodules",
		"/__avatar?url=https://avatars.githubusercontent.com/u/1", "/__markdown-image?owner=o&repo=r&ref=main&path=a.png",
	} {
		c.GetJSON(path).AssertUnauthorized().AssertJSONMissingPath("error")
	}
	for _, path := range []string{"/ui/prs/status", pr + "/load", pr + "/merge", pr + "/close", pr + "/comments", pr + "/review/drafts", pr + "/review/submit"} {
		c.PostJSON(path, map[string]string{}).AssertUnauthorized()
	}
	c.DeleteJSON(pr + "/review").AssertUnauthorized()
}

func TestPR_ServerList_ReportsSearchErrorsInTheResult(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")

	c.ActingAs(alice).GetJSON("/ui/prs?include_drafts=true").AssertOK().AssertJSONPath("error", "not authenticated")
	c.ActingAs(alice).GetJSON("/ui/prs/search?q=fix").AssertOK().AssertJSONPath("error", "not authenticated")
}

func TestPR_ServerPRRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.PostJSON(pr+"/load", nil).AssertUnauthorized().AssertJSONPath("message", "auth: not authenticated")
	alice.PostJSON("/ui/prs/o/r/x/load", nil).AssertNotFound()
	alice.GetJSON(pr + "/overview").AssertUnauthorized()
	alice.GetJSON(pr + "/timeline").AssertUnauthorized()
	alice.PostJSON(pr+"/merge", map[string]string{"method": "squash", "head_sha": "abc"}).AssertUnauthorized()
	alice.PostJSON(pr+"/close", nil).AssertUnauthorized()
	alice.PostJSON(pr+"/comments/5/suggestion", map[string]string{"commit_message": "m"}).AssertUnauthorized()
	alice.PostJSON(pr+"/comments/x/suggestion", map[string]string{"commit_message": "m"}).AssertNotFound()
}

func TestPR_ServerFileRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.GetJSON(pr + "/files").AssertUnauthorized()
	alice.GetJSON(pr + "/files/viewed").AssertUnauthorized()
	alice.PostJSON(pr+"/files/viewed", map[string]any{"path": "a.go", "viewed": true}).AssertUnauthorized()
	alice.GetJSON(pr + "/files/head?path=a.go").AssertUnauthorized()
	alice.GetJSON(pr + "/files/diff?path=a.go&pointer=false").AssertUnauthorized()
}

func TestPR_ServerThreadRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.GetJSON(pr + "/threads?include_resolved=true").AssertUnauthorized()
	alice.PostJSON(pr+"/threads/reload", nil).AssertUnauthorized()
	alice.PostJSON(pr+"/threads/7/replies", map[string]string{"body": ""}).AssertUnprocessable()
	alice.PostJSON(pr+"/threads/x/replies", map[string]string{"body": "hi"}).AssertNotFound()
	alice.PostJSON(pr+"/threads/7/resolve", nil).AssertUnauthorized()
	alice.PostJSON(pr+"/threads/7/unresolve", nil).AssertUnauthorized()
	alice.PutJSON(pr+"/bodies/issue_comment/7", map[string]string{"expected": "a", "next": "b"}).AssertUnauthorized()
	alice.DeleteJSON(pr + "/bodies/issue_comment/7").AssertUnauthorized()
}

func TestPR_ServerReviewRoutes_MapErrorPrefixes(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	alice.PostJSON(pr+"/review/sync", nil).AssertUnauthorized()
	alice.PostJSON(pr+"/review/drafts", draft("x")).AssertUnauthorized()
	alice.PutJSON(pr+"/review/drafts/0", map[string]string{"expected": "x", "body": "y"}).AssertStatus(409)
	alice.DeleteJSON(pr+"/review/drafts/0", map[string]string{"expected": "x"}).AssertStatus(409)
	alice.PostJSON(pr+"/comments", draft("x")).AssertUnauthorized()
	alice.PostJSON(pr+"/review/submit", map[string]string{"verdict": "COMMENT", "head_sha": "abc"}).AssertUnauthorized()
	alice.PostJSON(pr+"/review/submit", map[string]string{"verdict": "APPROVE"}).AssertUnprocessable()
	alice.DeleteJSON(pr + "/review").AssertNoContent()
	alice.GetJSON(pr + "/review/submodules?retry=true").AssertUnauthorized()
}

func TestPR_InvalidName_IsRefusedBeforeGitHub(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(tokenUser(t, c, 1, "alice"))
	gh := &testgithub.PRs{}
	testgithub.Serve(t, gh)

	for _, id := range []string{"o%2Fx/r/1", "o/r%3Fa/1", "o/r%23/1", "o%20o/r/1", "o/%2E%2E/1", "o/" + strings.Repeat("r", 101) + "/1", "o/r/0", "o/r/-1"} {
		alice.GetJSON("/ui/prs/" + id + "/overview").AssertUnprocessable()
		alice.PostJSON("/ui/prs/"+id+"/close", nil).AssertUnprocessable()
	}
	assert.Empty(t, gh.Calls())
}

func TestPR_TwoPRsOfOneUser_KeepTheirOwnDrafts(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(tokenUser(t, c, 1, "alice"))
	testgithub.Serve(t, &testgithub.PRs{})

	alice.PostJSON("/ui/prs/o/r/1/review/drafts", draft("on one")).AssertOK().AssertJSONPath("head_sha", "sha1")
	alice.PostJSON("/ui/prs/o/r/2/review/drafts", draft("on two")).AssertOK().AssertJSONPath("head_sha", "sha2")

	alice.PostJSON("/ui/prs/o/r/1/review/sync", nil).AssertOK().AssertJSONCount("comments", 1).AssertJSONPath("comments.0.body", "on one")
	alice.GetJSON("/ui/prs/o/r/1/overview").AssertOK().AssertJSONPath("summary.number", 1)
}

func TestPR_TwoServerUsers_ReachOnlyTheirOwnReviewState(t *testing.T) {
	c := tests.New(t)
	alice, bob := c.ActingAs(tokenUser(t, c, 1, "alice")), c.ActingAs(tokenUser(t, c, 2, "bob"))
	testgithub.Serve(t, &testgithub.PRs{})

	alice.PostJSON(pr+"/review/drafts", draft("secret")).AssertOK().AssertJSONCount("comments", 1)

	bob.PostJSON(pr+"/review/sync", nil).AssertOK().AssertJSONPath("has_pending", false)
	bob.PutJSON(pr+"/review/drafts/0", map[string]string{"expected": "secret", "body": "y"}).AssertStatus(409)
	bob.DeleteJSON(pr+"/review/drafts/0", map[string]string{"expected": "secret"}).AssertStatus(409)
	bob.DeleteJSON(pr + "/review").AssertNoContent()
	bob.GetJSON(pr+"/overview").AssertOK().AssertJSONPath("summary.title", "o/r#1 for bob")

	alice.PostJSON(pr+"/review/sync", nil).AssertOK().AssertJSONPath("comments.0.body", "secret")
	alice.GetJSON(pr+"/overview").AssertOK().AssertJSONPath("summary.title", "o/r#1 for alice")
}

func TestPRStatuses_Server_AnswersInOrder(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(tokenUser(t, c, 1, "alice"))
	guestToGitHub := c.ActingAs(githubUser(t, c, 2, "bob"))
	testgithub.Serve(t, &testgithub.PRs{})
	query := map[string]any{"prs": []map[string]any{{"owner": "o", "repo": "r", "number": 7}, {"owner": "o", "repo": "s", "number": 3}}}

	alice.PostJSON("/ui/prs/status", query).AssertOK().AssertJSONCount("heads", 0).AssertJSONMissingPath("error").
		AssertJSONPath("prs.0.title", "PR 7").AssertJSONPath("prs.1.repo", "s").AssertJSONPath("prs.1.number", 3)
	guestToGitHub.PostJSON("/ui/prs/status", query).AssertUnauthorized().AssertJSONPath("message", "auth: not authenticated")
	alice.PostJSON("/ui/prs/status", map[string]any{"prs": []map[string]any{{"owner": "o", "repo": "..", "number": 7}}}).AssertUnprocessable()
	alice.PostJSON("/ui/prs/status", map[string]any{"prs": make([]map[string]any, 101)}).AssertUnprocessable()
	alice.PostJSON("/ui/prs/status", map[string]any{"heads": []map[string]any{{"owner": "o", "repo": "r"}}}).AssertUnprocessable()
}

func TestLocalReview_Server_IsNotRouted(t *testing.T) {
	c := tests.New(t)
	alice := c.ActingAs(githubUser(t, c, 1, "alice"))

	for _, path := range []string{"/files", "/files/viewed", "/files/diff?path=a.txt"} {
		alice.GetJSON("/ui/local/1" + path).AssertNotFound()
	}
	for _, path := range []string{"/files/viewed", "/review/sync", "/review/drafts"} {
		alice.PostJSON("/ui/local/1"+path, map[string]string{}).AssertNotFound()
	}
	alice.PutJSON("/ui/local/1/review/drafts/0", map[string]string{}).AssertNotFound()
	alice.DeleteJSON("/ui/local/1/review/drafts/0").AssertNotFound()
	alice.DeleteJSON("/ui/local/1/review").AssertNotFound()
}

// newCheckout returns a new repository whose a.txt has an uncommitted change.
func newCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(text string) { require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte(text), 0o600)) }
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	git("init", "-q", "-b", "main")
	write("a\n")
	git("add", ".")
	git("commit", "-q", "-m", "a")
	write("b\n")
	return dir
}

func TestLocalReview_Desktop_ReviewsTheOpenCheckout(t *testing.T) {
	c, window := tests.NewDesktopWindow(t)
	reviews := window.Reviews().Local()
	session, err := reviews.StartLocalReview(newCheckout(t), gitlocal.BaseHEAD)
	require.NoError(t, err)
	t.Cleanup(func() { reviews.StopLocalReview(session) })
	local := fmt.Sprintf("/ui/local/%d", session)

	c.GetJSON(local+"/files").AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.filename", "a.txt")
	c.GetJSON(local + "/files/diff?path=a.txt").AssertOK()
	c.GetJSON(local + "/files/diff?path=b.txt").AssertNotFound()
	c.PostJSON(local+"/files/viewed", map[string]any{"path": "a.txt", "viewed": true}).AssertOK()
	c.GetJSON(local+"/files/viewed").AssertOK().AssertJSONPath("files.0.path", "a.txt")

	c.PostJSON(local+"/review/drafts", draft("x")).AssertOK().AssertJSONCount("comments", 1)
	c.PutJSON(local+"/review/drafts/0", map[string]string{"expected": "x", "body": "y"}).AssertOK()
	c.PostJSON(local+"/review/sync", nil).AssertOK().AssertJSONPath("comments.0.body", "y")
	c.DeleteJSON(local+"/review/drafts/0", map[string]string{"expected": "x"}).AssertStatus(409)
	c.DeleteJSON(local+"/review/drafts/0", map[string]string{"expected": "y"}).AssertOK().AssertJSONPath("has_pending", false)
	c.DeleteJSON(local + "/review").AssertNoContent()
}

func TestLocalReview_DesktopSessionReplaced_IsRefused(t *testing.T) {
	c, window := tests.NewDesktopWindow(t)
	reviews := window.Reviews().Local()
	c.GetJSON("/ui/local/1/files").AssertStatus(409)
	c.GetJSON("/ui/local/x/files").AssertNotFound()

	first, err := reviews.StartLocalReview(newCheckout(t), gitlocal.BaseHEAD)
	require.NoError(t, err)
	second, err := reviews.StartLocalReview(newCheckout(t), gitlocal.BaseHEAD)
	require.NoError(t, err)

	c.GetJSON(fmt.Sprintf("/ui/local/%d/files", first)).AssertStatus(409)
	c.PostJSON(fmt.Sprintf("/ui/local/%d/review/drafts", first), draft("x")).AssertStatus(409)
	c.GetJSON(fmt.Sprintf("/ui/local/%d/files", second)).AssertOK()

	reviews.StopLocalReview(second)
	c.GetJSON(fmt.Sprintf("/ui/local/%d/files", second)).AssertStatus(409)
}

func TestLocalReview_DesktopPRRoutes_StayApart(t *testing.T) {
	c, window := tests.NewDesktopWindow(t)
	session, err := window.Reviews().Local().StartLocalReview(newCheckout(t), gitlocal.BaseHEAD)
	require.NoError(t, err)
	t.Cleanup(func() { window.Reviews().Local().StopLocalReview(session) })
	c.PostJSON(fmt.Sprintf("/ui/local/%d/review/drafts", session), draft("x")).AssertOK()

	c.GetJSON(pr + "/files").AssertUnauthorized()
	c.PutJSON(pr+"/review/drafts/0", map[string]string{"expected": "x", "body": "y"}).AssertStatus(409)
	c.PostJSON(fmt.Sprintf("/ui/local/%d/merge", session), nil).AssertNotFound()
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
