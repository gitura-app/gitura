package app

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/gitlocal"
	"app/internal/model"
	"app/internal/review"
	"app/internal/testgithub"
)

func TestRunVars_ThreadComment_FillsPRAndCommentValues(t *testing.T) {
	a := New("")
	loaded := review.Loaded{
		PR: &model.PullRequestSummary{Number: 7, Owner: "o", Repo: "r", HeadBranch: "feat", BaseBranch: "main", AuthorLogin: "alice"},
		Threads: []model.CommentThreadDTO{{
			RootID: 1, Path: "a.go", Line: 12,
			Comments: []model.ReviewCommentDTO{{ID: 1, AuthorLogin: "bob"}, {ID: 2, AuthorLogin: "carol"}},
		}},
	}

	got := a.runVars(loaded, model.RunContext{ThreadRootID: 1, CommentID: 2})
	want := map[string]string{
		"pr_number": "7", "repo": "o/r", "head_branch": "feat", "base_branch": "main",
		"author": "alice", "comment_author": "carol", "file": "a.go", "line": "12", "pr_title": "", "pr_url": "",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}

	if got := New("").runVars(review.Loaded{}, model.RunContext{}); got["pr_number"] != "" || len(got) != len(want) {
		t.Errorf("no PR: got %v, want every variable empty", got)
	}
}

func TestRunVars_PendingComment_FillsFileLineAndViewer(t *testing.T) {
	a := New("")
	signInAs(a, nil, "me")

	got := a.runVars(review.Loaded{}, model.RunContext{Path: "b.go", Line: 5})
	if got["file"] != "b.go" || got["line"] != "5" || got["comment_author"] != "me" {
		t.Errorf("got file=%q line=%q comment_author=%q, want b.go 5 me", got["file"], got["line"], got["comment_author"])
	}
}

// runApp returns an App with a database and settings of its own, signed in to a GitHub on which every PR exists.
func runApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newTestApp(t, t.TempDir())
	testgithub.Serve(t, &testgithub.PRs{})
	signInWithToken(t, a, "me")
	return a
}

func loadPR(t *testing.T, a *App, id model.PRID) {
	t.Helper()
	require.NoError(t, a.Reviews().With(id, func(s *review.Session) error {
		_, err := s.LoadPR()
		return err
	}))
}

// openCheckout opens a new checkout for local review and returns its folder and session.
func openCheckout(t *testing.T, a *App) (string, int64) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "a")
	session, err := a.Reviews().Local().StartLocalReview(dir, gitlocal.BaseHEAD)
	require.NoError(t, err)
	t.Cleanup(func() { a.Reviews().Local().StopLocalReview(session) })
	return dir, session
}

func TestRunTarget_AnotherPRLoadedLast_IsThePRNamed(t *testing.T) {
	a := runApp(t)
	first, last := model.PRID{Owner: "o", Repo: "r", Number: 1}, model.PRID{Owner: "o", Repo: "r", Number: 2}
	require.NoError(t, a.SetPRLocalPath("o", "r", 1, "/src/one"))
	require.NoError(t, a.SetPRLocalPath("o", "r", 2, "/src/two"))
	loadPR(t, a, first)
	loadPR(t, a, last)
	openCheckout(t, a)

	loaded, dir, err := a.runTarget(model.RunContext{PR: &first})

	require.NoError(t, err)
	assert.Equal(t, 1, loaded.PR.Number)
	assert.Equal(t, "feat1", loaded.PR.HeadBranch)
	assert.Empty(t, loaded.LocalDir)
	assert.Equal(t, "/src/one", dir)
}

func TestRunTarget_PRNotLoaded_LoadsIt(t *testing.T) {
	a := runApp(t)
	loaded, dir, err := a.runTarget(model.RunContext{PR: &model.PRID{Owner: "o", Repo: "r", Number: 3}})
	require.NoError(t, err)
	require.NotNil(t, loaded.PR)
	assert.Equal(t, 3, loaded.PR.Number)
	assert.Empty(t, dir, "no clone is known")
}

func TestRunTarget_UnusablePR_ReturnsError(t *testing.T) {
	a := runApp(t)
	_, _, err := a.runTarget(model.RunContext{PR: &model.PRID{Owner: "o", Repo: "..", Number: 1}})
	assert.ErrorContains(t, err, "validation:")

	a.clearToken()
	_, _, err = a.runTarget(model.RunContext{PR: &model.PRID{Owner: "o", Repo: "r", Number: 1}})
	assert.ErrorContains(t, err, "auth:")
}

func TestRunTarget_NoPR_IsTheLocalCheckoutNamed(t *testing.T) {
	a := runApp(t)
	loadPR(t, a, model.PRID{Owner: "o", Repo: "r", Number: 1})
	_, _, err := a.runTarget(model.RunContext{})
	require.ErrorContains(t, err, "conflict:", "no checkout is open")

	want, session := openCheckout(t, a)
	loaded, dir, err := a.runTarget(model.RunContext{LocalSession: session})
	require.NoError(t, err)
	assert.Nil(t, loaded.PR)
	assert.Equal(t, want, dir)

	openCheckout(t, a)
	_, _, err = a.runTarget(model.RunContext{LocalSession: session})
	assert.ErrorContains(t, err, "conflict:", "a run never moves to another checkout")
}
