package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/db"

	"app/internal/guide"
	"app/internal/model"
	"app/internal/testdb"
)

func newTestAppWithGuides(t *testing.T) *App {
	t.Helper()
	a := newTestApp(t, t.TempDir())
	var user int64
	a.ctx, user = testdb.Context(t)
	a.guides = guide.NewStore(user)
	return a
}

func writeTour(t *testing.T, dir, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "x.tour.json"), []byte(body), 0o600))
}

func TestParseArgs_Tour_ReturnsTourTarget(t *testing.T) {
	la, err := parseArgs([]string{"--focus", "--tour", "x.json"}, "/w", io.Discard)
	require.NoError(t, err)
	assert.True(t, la.focus)
	assert.Equal(t, &launchTarget{dir: "/w", ref: "x.json", tour: true}, la.target)

	for _, args := range [][]string{{"--tour", "x.json", "12"}, {"--tour", "x.json", "--local"}, {"--tour", "x.json", "--repo", "o/r"}} {
		_, err := parseArgs(args, "/w", io.Discard)
		assert.Error(t, err, args)
	}
}

func TestTakeLaunch_Tour_ImportsGuide(t *testing.T) {
	a := newTestAppWithGuides(t)
	var err error
	client, err := github.NewClient()
	require.NoError(t, err)
	signInAs(a, client, "")
	dir := t.TempDir()
	writeTour(t, dir, `{"version":1,"title":"Shared","stops":[{"id":"a","title":"A","pr":"acme/api#1"}]}`)
	a.launch.Store(&launchTarget{dir: dir, ref: "x.tour.json", tour: true})

	l, err := a.TakeLaunch()
	require.NoError(t, err)
	r, err := a.GetGuide(l.GuideID)
	require.NoError(t, err)
	assert.Equal(t, "Shared", r.Title)
	assert.False(t, r.Agent)
}

func TestExportGuide_ThenImportGuide_RecreatesReview(t *testing.T) {
	a := newTestAppWithGuides(t)
	id, err := a.ImportGuide(`{"version":1,"title":"Shared Tour","stops":[{"id":"a","title":"A","pr":"acme/api#1"}]}`)
	require.NoError(t, err)

	f, err := a.ExportGuide(id, false)
	require.NoError(t, err)
	assert.Equal(t, guide.FileName("Shared Tour"), f.Name)

	again, err := a.ImportGuide(f.Content)
	require.NoError(t, err)
	r, err := a.GetGuide(again)
	require.NoError(t, err)
	assert.Equal(t, "Shared Tour", r.Title)
	assert.NotEqual(t, id, again)
}

func TestImportGuide_InvalidTour_ReturnsValidationError(t *testing.T) {
	a := newTestAppWithGuides(t)
	_, err := a.ImportGuide(`{"version":1,"title":"x","stops":[]}`)
	assert.ErrorContains(t, err, "validation:")
}

func TestTakeLaunch_InvalidTour_ReturnsValidationError(t *testing.T) {
	a := newTestAppWithGuides(t)
	var err error
	client, err := github.NewClient()
	require.NoError(t, err)
	signInAs(a, client, "")
	dir := t.TempDir()
	writeTour(t, dir, `{"version":1,"title":"x","stops":[]}`)
	a.launch.Store(&launchTarget{dir: dir, ref: "x.tour.json", tour: true})
	_, err = a.TakeLaunch()
	assert.ErrorContains(t, err, "validation:")
}

func TestResolveGuideLocal_PathOrClone_ReturnsCheckout(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newTestAppWithGuides(t)
	here := t.TempDir()
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{
		{ID: "here", Title: "h", Local: &model.GuideLocalTarget{Path: here}},
		{ID: "gone", Title: "g", Local: &model.GuideLocalTarget{Path: "/nonexistent/x", Repo: "acme/web"}},
		{ID: "pr", Title: "p", PR: "acme/api#1"},
	}})
	require.NoError(t, err)
	r, err := a.guides.Create(a.ctx, tour, true, false)
	require.NoError(t, err)

	got, err := a.ResolveGuideLocal(r.ID, "here")
	require.NoError(t, err)
	assert.Equal(t, here, got)
	got, err = a.ResolveGuideLocal(r.ID, "gone")
	require.NoError(t, err)
	assert.Empty(t, got, "no clone of acme/web is known")
	_, err = a.ResolveGuideLocal(r.ID, "pr")
	assert.ErrorContains(t, err, "validation:")

	imported, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.guides.AttachAgent(a.ctx, imported.ID))
	got, err = a.ResolveGuideLocal(imported.ID, "here")
	require.NoError(t, err)
	assert.Empty(t, got, "a path a shared tour names is never opened by itself, even once an agent follows it")
}

func TestResolveGuideLocal_PathOfAnotherRepo_IsNotUsed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newTestAppWithGuides(t)
	clone, other := t.TempDir(), t.TempDir()
	for dir, origin := range map[string]string{clone: "https://github.com/Acme/Web.git", other: "git@github.com:acme/api.git"} {
		gitRun(t, dir, "init", "-q")
		gitRun(t, dir, "remote", "add", "origin", origin)
	}
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{
		{ID: "clone", Title: "c", Local: &model.GuideLocalTarget{Path: clone, Repo: "acme/web"}},
		{ID: "other", Title: "o", Local: &model.GuideLocalTarget{Path: other, Repo: "acme/web"}},
	}})
	require.NoError(t, err)
	r, err := a.guides.Create(a.ctx, tour, true, false)
	require.NoError(t, err)

	got, err := a.ResolveGuideLocal(r.ID, "clone")
	require.NoError(t, err)
	assert.Equal(t, clone, got)
	got, err = a.ResolveGuideLocal(r.ID, "other")
	require.NoError(t, err)
	assert.Empty(t, got, "a path holding another repository must not be reviewed as acme/web")

	// A clone saved for acme/web that now holds acme/api isn't offered for acme/web either.
	require.NoError(t, a.SetPRLocalPath("acme", "web", 1, other))
	imported, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	got, err = a.ResolveGuideLocal(imported.ID, "clone")
	require.NoError(t, err)
	assert.Empty(t, got)
	require.NoError(t, a.SetPRLocalPath("acme", "web", 2, clone))
	got, err = a.ResolveGuideLocal(imported.ID, "clone")
	require.NoError(t, err)
	assert.Equal(t, clone, got)
}

func TestPublishGuideReview_BadChoice_ReturnsValidationError(t *testing.T) {
	a := newTestAppWithGuides(t)
	for _, c := range []model.GuidePublishChoice{
		{PR: "nope", Verdict: "APPROVE"},
		{PR: "acme/api#1", Verdict: "LGTM"},
		{PR: "acme/api#1", Verdict: "REQUEST_CHANGES", Body: " "},
	} {
		_, err := a.PublishGuideReview("id", c)
		assert.ErrorContains(t, err, "validation:", c)
	}
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{
		{ID: "a", Title: "a", PR: "acme/api#1"},
		{ID: "b", Title: "b", PR: "acme/api#2"},
	}})
	require.NoError(t, err)
	r, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	_, err = a.PublishGuideReview(r.ID, model.GuidePublishChoice{PR: "acme/api#3", Verdict: "APPROVE"})
	assert.ErrorContains(t, err, "not a PR in this review")
	require.NoError(t, a.guides.CompletePost(a.ctx, r.ID, "acme/api#2", "", "https://github.com/acme/api/pull/2#pullrequestreview-9"))
	_, err = a.PublishGuideReview(r.ID, model.GuidePublishChoice{PR: "acme/api#2", Verdict: "APPROVE"})
	assert.ErrorContains(t, err, "already posted", "a retry must not post a second review")
	require.NoError(t, a.guides.SetVerdict(a.ctx, r.ID, "a", "approve", "", ""))
	_, err = a.PublishGuideReview(r.ID, model.GuidePublishChoice{PR: "acme/api#1", Verdict: "REQUEST_CHANGES", Body: "x"})
	assert.ErrorContains(t, err, "changed; review the summary again", "a choice another window showed before the verdict changed")
	_, err = a.PublishGuideReview(r.ID, model.GuidePublishChoice{PR: "ACME/api#1", Verdict: "APPROVE"})
	assert.ErrorContains(t, err, "auth:", "a stop's PR matches regardless of casing")
}

func TestPublishGuideReview_OwnPR_PostsOnlyTheShownAction(t *testing.T) {
	var events []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			var req github.PullRequestReviewRequest
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			events = append(events, req.GetEvent())
			_, _ = w.Write([]byte(`{"id": 7, "html_url": "https://github.com/o/r/pull/1#pullrequestreview-7"}`))
		case strings.HasSuffix(r.URL.Path, "/pulls/1"):
			_, _ = w.Write([]byte(`{"number": 1, "user": {"login": "Me"}, "head": {"sha": "h1"}}`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	a := newTestAppWithGuides(t)
	signInAs(a, client, "me")
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "o/r#1"}}})
	require.NoError(t, err)
	g, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.guides.SetVerdict(a.ctx, g.ID, "a", "approve", "lgtm", "h1"))

	effective, err := a.GuideEffectiveVerdict("o/r#1", "APPROVE")
	require.NoError(t, err)
	assert.Equal(t, "COMMENT", effective)
	_, err = a.PublishGuideReview(g.ID, model.GuidePublishChoice{PR: "o/r#1", Verdict: "APPROVE", Body: "lgtm"})
	assert.ErrorContains(t, err, "validation: GitHub would receive COMMENT", "the reviewer was shown an approval")
	assert.Empty(t, events)
	url, err := a.PublishGuideReview(g.ID, model.GuidePublishChoice{PR: "o/r#1", Verdict: "APPROVE", Effective: "COMMENT", Body: "lgtm"})
	require.NoError(t, err)
	assert.Contains(t, url, "pullrequestreview-7")
	assert.Equal(t, []string{"COMMENT"}, events)
}

func TestSetGuideVerdict_HeadGiven_RecordsTheRenderedHead(t *testing.T) {
	a := newTestAppWithGuides(t)
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "acme/api#1"}}})
	require.NoError(t, err)
	r, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	h1, h2 := strings.Repeat("1", 40), strings.Repeat("2", 40)

	assert.ErrorContains(t, a.SetGuideVerdict(r.ID, "a", "approve", "", "HEAD"), "validation:")
	require.NoError(t, a.SetGuideVerdict(r.ID, "a", "approve", "", h1))
	require.NoError(t, a.SetGuideVerdict(r.ID, "a", "approve", "ok", h2))
	shas, err := a.guides.ReviewedSHAs(a.ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, h1, shas["a"], "a comment edit doesn't vouch for the head the verdict wasn't given at")
	require.NoError(t, a.SetGuideVerdict(r.ID, "a", "comment", "ok", ""))
	shas, err = a.guides.ReviewedSHAs(a.ctx, r.ID)
	require.NoError(t, err)
	assert.Empty(t, shas["a"], "a verdict given while the diff's revision is unknown records none")
}

func TestPostOnce_RetryAfterUncertainPost_FindsTheFirstDespiteAnEditedBody(t *testing.T) {
	var posts int
	lookupFails := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			posts++
			w.WriteHeader(http.StatusBadGateway)
		case lookupFails:
			w.WriteHeader(http.StatusInternalServerError)
		case strings.HasSuffix(r.URL.Path, "/reviews"):
			_, _ = w.Write([]byte(`[{"id": 7, "state": "APPROVED", "body": "first", "commit_id": "h1", "user": {"login": "me"},
				"submitted_at": "` + time.Now().UTC().Add(time.Second).Format(time.RFC3339) + `", "html_url": "https://github.com/o/r/pull/1#pullrequestreview-7"}]`))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	a := newTestAppWithGuides(t)
	signInAs(a, client, "me")
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "o/r#1"}}})
	require.NoError(t, err)
	g, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.guides.SetVerdict(a.ctx, g.ID, "a", "approve", "", "h1"))
	target := publishTarget{owner: "o", repo: "r", number: 1, verdict: "APPROVE"}
	req := func(body string) *github.PullRequestReviewRequest {
		event, head := "APPROVE", "h1"
		return &github.PullRequestReviewRequest{CommitID: &head, Body: &body, Event: &event}
	}

	_, err = a.postOnce(a.guides, g.ID, target, req("first"), false)
	require.Error(t, err)
	lookupFails = false
	got, err := a.postOnce(a.guides, g.ID, target, req("edited"), false)
	require.NoError(t, err)
	assert.Equal(t, int64(7), got.GetID(), "the first post went through, so the edited one must not be sent")
	assert.Equal(t, 1, posts)
	_, err = a.postOnce(a.guides, g.ID, target, req("again"), false)
	assert.ErrorContains(t, err, "already posted")
	assert.Equal(t, 1, posts)
}

func TestPostOnce_UnfoundPostWithNoAnswer_SendsAgainOnlyWhenForced(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		resend bool
	}{
		{"no answer to go by", http.StatusBadGateway, false},
		{"definite refusal", http.StatusUnprocessableEntity, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					posts++
					w.WriteHeader(tc.status)
					return
				}
				_, _ = w.Write([]byte(`[]`))
			}))
			defer srv.Close()
			base := srv.URL + "/"
			client, err := github.NewClient(github.WithURLs(&base, nil))
			require.NoError(t, err)
			a := newTestAppWithGuides(t)
			signInAs(a, client, "me")
			tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "o/r#1"}}})
			require.NoError(t, err)
			g, err := a.guides.Create(a.ctx, tour, false, true)
			require.NoError(t, err)
			require.NoError(t, a.guides.SetVerdict(a.ctx, g.ID, "a", "approve", "", "h1"))
			target := publishTarget{owner: "o", repo: "r", number: 1, verdict: "APPROVE"}
			event, head, body := "APPROVE", "h1", ""
			req := &github.PullRequestReviewRequest{CommitID: &head, Body: &body, Event: &event}

			_, err = a.postOnce(a.guides, g.ID, target, req, false)
			require.Error(t, err)
			_, err = a.postOnce(a.guides, g.ID, target, req, false)
			if !tc.resend {
				assert.ErrorIs(t, err, errUnconfirmed, "GitHub may have taken the first without listing it yet")
				assert.Equal(t, 1, posts)
				_, err = a.postOnce(a.guides, g.ID, target, req, true)
			}
			require.Error(t, err)
			assert.NotErrorIs(t, err, errUnconfirmed)
			assert.Equal(t, 2, posts, "a definite refusal, or Post anyway, sends again")
		})
	}
}

func TestPostOnce_ReviewCannotOpen_ReleasesTheClaim(t *testing.T) {
	a := newTestAppWithGuides(t)
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "o/r#1"}}})
	require.NoError(t, err)
	g, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.guides.SetVerdict(a.ctx, g.ID, "a", "approve", "", "h1"))
	target := publishTarget{owner: "o", repo: "r", number: 0, verdict: "APPROVE"}
	for range 2 {
		_, err = a.postOnce(a.guides, g.ID, target, &github.PullRequestReviewRequest{}, false)
		require.ErrorContains(t, err, "validation:", "the first try's claim must not block the second")
	}
}

func TestPostOnce_ForcedRetryRefused_KeepsTheFirstUnconfirmed(t *testing.T) {
	statuses := []int{http.StatusBadGateway, http.StatusUnprocessableEntity}
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(statuses[min(posts, len(statuses)-1)])
			posts++
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	a := newTestAppWithGuides(t)
	signInAs(a, client, "me")
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "o/r#1"}}})
	require.NoError(t, err)
	g, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.guides.SetVerdict(a.ctx, g.ID, "a", "approve", "", "h1"))
	target := publishTarget{owner: "o", repo: "r", number: 1, verdict: "APPROVE"}
	event, head, body := "APPROVE", "h1", ""
	req := &github.PullRequestReviewRequest{CommitID: &head, Body: &body, Event: &event}

	_, err = a.postOnce(a.guides, g.ID, target, req, false)
	require.Error(t, err, "the first post gets no answer")
	_, err = a.postOnce(a.guides, g.ID, target, req, true)
	require.Error(t, err, "Post anyway is refused outright")
	_, err = a.postOnce(a.guides, g.ID, target, req, false)
	assert.ErrorIs(t, err, errUnconfirmed, "the first post may still have landed")
	assert.Equal(t, 2, posts)
}

func TestPostOnce_PostedButNotRecorded_NextPublishRecordsItWithoutPosting(t *testing.T) {
	a := newTestAppWithGuides(t)
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		// Another window takes the claim while GitHub takes the post, so recording it fails.
		_, err := db.Exec(a.ctx, `UPDATE guide_posts SET token = 'other'`)
		assert.NoError(t, err)
		_, _ = w.Write([]byte(`{"id": 7, "html_url": "https://github.com/o/r/pull/1#pullrequestreview-7"}`))
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	signInAs(a, client, "me")
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "o/r#1"}}})
	require.NoError(t, err)
	g, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.guides.SetVerdict(a.ctx, g.ID, "a", "approve", "", "h1"))
	event, head, body := "APPROVE", "h1", ""
	req := &github.PullRequestReviewRequest{CommitID: &head, Body: &body, Event: &event}

	_, err = a.postOnce(a.guides, g.ID, publishTarget{owner: "o", repo: "r", number: 1, verdict: "APPROVE"}, req, false)
	require.ErrorIs(t, err, errUnrecorded)

	url, err := a.PublishGuideReview(g.ID, model.GuidePublishChoice{PR: "o/r#1", Verdict: "APPROVE"})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/o/r/pull/1#pullrequestreview-7", url)
	assert.Equal(t, 1, posts, "the post GitHub has is recorded, not sent again")
	got, err := a.guides.Get(a.ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{url}, got.Published)
}

func TestSetGuideComment_VerdictGivenElsewhere_KeepsThatVerdict(t *testing.T) {
	a := newTestAppWithGuides(t)
	tour, err := guide.NormalizeTour(model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "acme/api#1"}}})
	require.NoError(t, err)
	r, err := a.guides.Create(a.ctx, tour, false, true)
	require.NoError(t, err)
	require.NoError(t, a.SetGuideVerdict(r.ID, "a", "request_changes", "", ""))
	require.NoError(t, a.SetGuideComment(r.ID, "a", "edited elsewhere"))
	got, err := a.GetGuide(r.ID)
	require.NoError(t, err)
	assert.Equal(t, "request_changes", got.Stops[0].Verdict)
	assert.Equal(t, "edited elsewhere", got.Stops[0].Comment)
}

func TestPRKey_SamePRAnyCasing_SameKey(t *testing.T) {
	assert.Equal(t, "acme/api#1", prKey(publishTarget{owner: "Acme", repo: "API", number: 1}))
}

func TestWritePrivate_OverSharedFile_LeavesOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.tour.json")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0o644))
	require.NoError(t, writePrivate(path, []byte("new")))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "new", string(got))
	info, err := os.Stat(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	left, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".tour-*"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestAbsIn_RelativeToDot_ReturnsAbsolutePath(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(wd, "x.tour.json"), absIn(".", "x.tour.json"))
	base := t.TempDir()
	abs := filepath.Join(base, "x.json")
	assert.Equal(t, abs, absIn(t.TempDir(), abs))
	assert.Equal(t, abs, absIn(base, "x.json"))
}

func TestGuideBindings_NoDatabase_ReturnDBError(t *testing.T) {
	a := New("")
	_, err := a.ListGuides()
	assert.ErrorContains(t, err, "db:")
	assert.Equal(t, "", a.TakeGuideOpen())
	a.openGuide("abc")
	assert.Equal(t, "abc", a.TakeGuideOpen())
	assert.Equal(t, "", a.TakeGuideOpen())
}
