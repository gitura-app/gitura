package review

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

// fakeComment is a comment in a fake review thread; review 9 is the viewer's pending review.
type fakeComment struct {
	id, body string
	review   int64
}

type fakeThread struct {
	id, path string
	line     int // 0 on a file thread
	comments []fakeComment
}

// fakeReviewGitHub serves review 9 on o/r#1 over REST and its threads over GraphQL, applying the review comment
// mutations gitura sends. fail makes the named mutation fail: "before" applying it, or "after".
type fakeReviewGitHub struct {
	t       *testing.T
	mu      sync.Mutex
	threads []*fakeThread
	state   string
	gone    bool
	seq     int
	fail    map[string]string
	// eventsFail answers that many submits with a 502, and failRead the read of review 9 with that number likewise.
	eventsFail, reads, failRead int
	// eventsApplied makes the submits eventsFail answers go through all the same; otherSubmit instead has another
	// client submit the review with that state meanwhile.
	eventsApplied bool
	otherSubmit   string
	// failDelete answers deletes of the review with a 502.
	failDelete    bool
	mutations     []string
	deletedReview bool
	submitted     map[string]any
}

func newFakeReviewGitHub(t *testing.T, threads ...*fakeThread) (*fakeReviewGitHub, *Session) {
	f := &fakeReviewGitHub{t: t, threads: threads, state: "PENDING", fail: map[string]string{}}
	fakeGraphQL(t, f.graphQL)
	srv := httptest.NewServer(http.HandlerFunc(f.rest))
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	app := signIn(&Session{ctx: context.Background(), prOwner: "o", prRepo: "r", prNumber: 1,
		prCache: &model.PullRequestSummary{HeadSHA: "sha"}, prFilesCache: []*github.CommitFile{}}, client, "me")
	return f, app
}

func (f *fakeReviewGitHub) rest(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	review := fmt.Sprintf(`{"id":9,"node_id":"PRR_9","state":%q,"commit_id":"sha","html_url":"https://review"}`, f.state)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/1/reviews":
		if f.gone {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`[` + review + `]`))
	case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/1/reviews/9":
		if f.reads++; f.reads == f.failRead {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if f.gone {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(review))
	case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/pulls/1/reviews/9/events":
		if f.eventsFail > 0 {
			f.eventsFail--
			if f.eventsApplied {
				f.state = "COMMENTED"
			}
			if f.otherSubmit != "" {
				f.state = f.otherSubmit
			}
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		require.NoError(f.t, json.NewDecoder(r.Body).Decode(&f.submitted))
		f.state = "COMMENTED"
		_, _ = w.Write([]byte(`{"id":9,"state":"COMMENTED","html_url":"https://review"}`))
	case r.Method == http.MethodDelete && f.failDelete:
		w.WriteHeader(http.StatusBadGateway)
	case r.Method == http.MethodDelete:
		f.deletedReview = true
		_, _ = w.Write([]byte(`{}`))
	default:
		f.t.Errorf("unexpected REST call %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}
}

func (f *fakeReviewGitHub) graphQL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	require.NoError(f.t, json.NewDecoder(r.Body).Decode(&req))
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Contains(req.Query, "reviewThreads") {
		_, _ = w.Write(f.threadsJSON())
		return
	}
	name := req.Query[strings.Index(req.Query, "{")+1:]
	name = strings.TrimSpace(name[:strings.Index(name, "(")])
	f.mutations = append(f.mutations, name)
	when := f.fail[name]
	delete(f.fail, name)
	if when == "before" {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	data := f.apply(name, req.Variables)
	if when == "after" {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	require.NoError(f.t, json.NewEncoder(w).Encode(map[string]any{"data": data}))
}

func (f *fakeReviewGitHub) apply(name string, v map[string]any) map[string]any {
	f.seq++
	id := fmt.Sprintf("C_new%d", f.seq)
	switch name {
	case "addPullRequestReviewThread":
		line := 0
		if l, ok := v["line"].(float64); ok {
			line = int(l)
		}
		f.threads = append(f.threads, &fakeThread{id: fmt.Sprintf("T_new%d", f.seq), path: v["path"].(string), line: line,
			comments: []fakeComment{{id, v["body"].(string), 9}}})
		return map[string]any{name: map[string]any{"thread": map[string]any{"comments": map[string]any{"nodes": []map[string]any{{"id": id, "body": v["body"]}}}}}}
	case "addPullRequestReviewThreadReply":
		th := f.thread(v["threadID"].(string))
		th.comments = append(th.comments, fakeComment{id, v["body"].(string), 9})
		return map[string]any{name: map[string]any{"comment": map[string]any{"id": id, "body": v["body"]}}}
	case "updatePullRequestReviewComment":
		f.comment(v["id"].(string)).body = v["body"].(string)
		return map[string]any{name: map[string]any{"pullRequestReviewComment": map[string]any{"id": v["id"], "body": v["body"]}}}
	case "deletePullRequestReviewComment":
		f.deleteComment(v["id"].(string))
	default:
		f.t.Errorf("unexpected mutation %s", name)
	}
	return map[string]any{name: map[string]any{}}
}

func (f *fakeReviewGitHub) thread(id string) *fakeThread {
	for _, th := range f.threads {
		if th.id == id {
			return th
		}
	}
	f.t.Fatalf("no thread %s", id)
	return nil
}

func (f *fakeReviewGitHub) comment(id string) *fakeComment {
	for _, th := range f.threads {
		for i := range th.comments {
			if th.comments[i].id == id {
				return &th.comments[i]
			}
		}
	}
	f.t.Fatalf("no comment %s", id)
	return nil
}

func (f *fakeReviewGitHub) deleteComment(id string) {
	for _, th := range f.threads {
		th.comments = slices.DeleteFunc(th.comments, func(c fakeComment) bool { return c.id == id })
	}
	f.threads = slices.DeleteFunc(f.threads, func(th *fakeThread) bool { return len(th.comments) == 0 })
}

func (f *fakeReviewGitHub) threadsJSON() []byte {
	var nodes []map[string]any
	for _, th := range f.threads {
		var comments []map[string]any
		for _, c := range th.comments {
			comments = append(comments, map[string]any{"id": c.id, "body": c.body, "path": th.path, "pullRequestReview": map[string]any{"databaseId": c.review}})
		}
		node := map[string]any{"id": th.id, "diffSide": "RIGHT", "subjectType": "LINE", "originalLine": th.line, "comments": map[string]any{"nodes": comments}}
		if th.line == 0 {
			node["subjectType"] = "FILE"
		}
		nodes = append(nodes, node)
	}
	out, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"reviewThreads": map[string]any{"nodes": nodes, "pageInfo": map[string]any{"hasNextPage": false}},
	}}}})
	return out
}

// ownBodies lists the bodies of review 9's comments on GitHub, thread by thread.
func (f *fakeReviewGitHub) ownBodies() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, th := range f.threads {
		for _, c := range th.comments {
			if c.review == 9 {
				out = append(out, c.body)
			}
		}
	}
	return out
}

// edit changes the fake GitHub as another client would.
func (f *fakeReviewGitHub) edit(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func syncedThreads() []*fakeThread {
	return []*fakeThread{
		{id: "T1", path: "a.go", line: 3, comments: []fakeComment{{"C1", "keep", 9}}},
		{id: "T2", path: "a.go", line: 5, comments: []fakeComment{{"C2", "edit me", 9}}},
		{id: "T3", path: "b.go", comments: []fakeComment{{"C3", "delete me", 9}}},
		{id: "T4", path: "a.go", line: 8, comments: []fakeComment{{"C4", "bot says", 8}, {"C5", "reply", 9}}},
	}
}

func draftBodies(t *testing.T, app *Session) []string {
	t.Helper()
	state, err := app.SyncPendingReview()
	require.NoError(t, err)
	var out []string
	for _, d := range state.Comments {
		out = append(out, d.Body)
	}
	return out
}

func draftAt(t *testing.T, app *Session, body string) int {
	t.Helper()
	i := slices.IndexFunc(app.pendingComments, func(d model.DraftCommentDTO) bool { return d.Body == body })
	require.GreaterOrEqual(t, i, 0, body)
	return i
}

func TestSubmitReview_SyncedReviewChangedHere_EditsItInPlaceAndNeverDeletesIt(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	require.Equal(t, []string{"keep", "edit me", "delete me", "reply"}, draftBodies(t, app))

	_, err := app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "edited")
	require.NoError(t, err)
	_, err = app.DeleteDraftComment(0, draftAt(t, app, "delete me"), "delete me")
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 7, Side: "RIGHT", Body: "new", HeadSHA: "sha"})
	require.NoError(t, err)

	res, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "done"})
	require.NoError(t, err)

	assert.False(t, f.deletedReview, "the review GitHub held is never deleted")
	assert.Equal(t, []string{"deletePullRequestReviewComment", "updatePullRequestReviewComment", "addPullRequestReviewThread"}, f.mutations)
	assert.ElementsMatch(t, []string{"keep", "edited", "reply", "new"}, f.ownBodies())
	assert.Equal(t, map[string]any{"event": "COMMENT", "body": "done"}, f.submitted)
	assert.Equal(t, "https://review", res.HTMLURL)
	assert.Nil(t, app.synced)
	assert.Empty(t, app.pendingComments)
}

func TestSubmitReview_SyncedReviewUnchanged_SubmitsItWithoutWrites(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)

	_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "APPROVE"})
	require.NoError(t, err)

	assert.Empty(t, f.mutations)
	assert.False(t, f.deletedReview)
	assert.Equal(t, "APPROVE", f.submitted["event"])
}

func TestSubmitReview_SyncedReviewChangedOnGitHub_MergesBothSidesAndSendsNothing(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "mine")
	require.NoError(t, err)
	_, err = app.UpdateDraftComment(0, draftAt(t, app, "reply"), "reply", "my reply")
	require.NoError(t, err)
	f.edit(func() {
		f.threads[0].comments[0].body = "keep, edited on GitHub" // unchanged here: GitHub's edit is taken
		f.threads[1].comments[0].body = "theirs"                 // edited on both sides: both kept
		f.threads = slices.Delete(f.threads, 2, 3)               // deleted there, unchanged here: gone
		f.threads[2].comments = f.threads[2].comments[:1]        // deleted there, edited here: kept as new
		f.threads = append(f.threads, &fakeThread{id: "T9", path: "c.go", line: 2, comments: []fakeComment{{"C9", "added by an agent", 9}}})
	})

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorIs(t, err, errSyncedChanged)
	assert.Empty(t, f.mutations, "nothing is sent until the merged drafts were seen")
	assert.Nil(t, f.submitted)
	assert.ElementsMatch(t, []string{"keep, edited on GitHub", "mine", "my reply", "theirs", "added by an agent"}, draftBodies(t, app))

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.NoError(t, err)
	assert.False(t, f.deletedReview)
	assert.ElementsMatch(t, []string{"keep, edited on GitHub", "mine", "theirs", "added by an agent", "my reply"}, f.ownBodies())
}

func TestSubmitReview_SyncedReviewEditedHereAndRemovedThere_KeepsTheEditAsANewComment(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.DeleteDraftComment(0, draftAt(t, app, "keep"), "keep")
	require.NoError(t, err)
	f.edit(func() { f.threads[0].comments[0].body = "keep, edited on GitHub" })

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorIs(t, err, errSyncedChanged)
	assert.Contains(t, draftBodies(t, app), "keep, edited on GitHub", "an edit on GitHub brings back a comment deleted here")
}

func TestSubmitReview_SyncedWritesFail_RetryReadsGitHubAndSendsEachChangeOnce(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "edited")
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 7, Side: "RIGHT", Body: "new", HeadSHA: "sha"})
	require.NoError(t, err)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "c.go", Side: "RIGHT", Body: "on the file", HeadSHA: "sha"})
	require.NoError(t, err)
	f.fail["updatePullRequestReviewComment"] = "after"

	// Each retry finds the failed write GitHub applied as its own, not as a change on GitHub to merge.
	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "502")
	f.fail["addPullRequestReviewThread"] = "after"
	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "502")
	f.fail["addPullRequestReviewThread"] = "before"
	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "502")
	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.NoError(t, err)

	assert.ElementsMatch(t, []string{"keep", "edited", "delete me", "reply", "new", "on the file"}, f.ownBodies(),
		"a write GitHub applied before failing is found on the retry, not sent again")
	assert.Equal(t, []string{
		"updatePullRequestReviewComment",
		"addPullRequestReviewThread",
		"addPullRequestReviewThread", "addPullRequestReviewThread",
	}, f.mutations)
	assert.False(t, f.deletedReview)
}

func TestSubmitReview_SyncedReviewDeletedOnGitHub_KeepsTheDraftsForANewReview(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	f.edit(func() { f.gone = true })

	_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "conflict: your pending review was deleted on GitHub")
	assert.Nil(t, app.synced)
	assert.Equal(t, []string{"keep", "edit me", "delete me", "reply"}, draftBodies(t, app))
	for _, d := range app.pendingComments {
		assert.Empty(t, d.RemoteID)
	}
}

func TestSubmitReview_SyncedReviewSubmittedOnGitHub_KeepsOnlyWhatChangedHere(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "edited")
	require.NoError(t, err)
	f.edit(func() { f.state = "COMMENTED" })

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "conflict: your pending review was submitted on GitHub")
	assert.Equal(t, []string{"edited"}, draftBodies(t, app))
}

func TestSubmitReview_SyncedSubmitOutcomeUnknownAndStillPending_SubmitsTheSameReviewAgain(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	f.eventsFail, f.failRead = 1, 2 // the submit's read-back, after the read before it

	_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "lgtm"})
	var u *uncertainError
	require.ErrorAs(t, err, &u)

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "lgtm"})
	require.NoError(t, err)
	assert.False(t, f.deletedReview, "a synced review still pending is submitted again, not deleted as an orphan")
	assert.Equal(t, "lgtm", f.submitted["body"])
}

func TestAddDraftComment_SyncedReviewOnOlderCommitWithoutDraftsLeft_ReturnsConflict(t *testing.T) {
	_, app := newFakeReviewGitHub(t)
	app.synced = &syncedReview{id: 9, commit: "old", known: map[string]string{}}
	app.pendingHeadSHA = "old"

	_, err := app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 1, Side: "RIGHT", Body: "x", HeadSHA: "sha"})
	require.ErrorContains(t, err, "conflict:")
}

func TestDeleteDraftComment_LastDraftOfSyncedReviewChangedOnGitHub_KeepsTheReviewWithItsChanges(t *testing.T) {
	f, app := newFakeReviewGitHub(t, &fakeThread{id: "T1", path: "a.go", line: 3, comments: []fakeComment{{"C1", "only", 9}}})
	draftBodies(t, app)
	f.edit(func() {
		f.threads = append(f.threads, &fakeThread{id: "T2", path: "a.go", line: 4, comments: []fakeComment{{"C2", "added by an agent", 9}}})
	})

	_, err := app.DeleteDraftComment(0, 0, "only")
	require.ErrorIs(t, err, errSyncedChangedKept)
	assert.False(t, f.deletedReview)
	assert.Equal(t, []string{"added by an agent"}, draftBodies(t, app))

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.NoError(t, err)
	assert.Equal(t, []string{"added by an agent"}, f.ownBodies(), "the deleted draft goes from GitHub on the submit")
}

func TestDeleteDraftComment_LastDraftOfSyncedReviewUnchanged_DiscardsTheReview(t *testing.T) {
	f, app := newFakeReviewGitHub(t, &fakeThread{id: "T1", path: "a.go", line: 3, comments: []fakeComment{{"C1", "only", 9}}})
	draftBodies(t, app)

	state, err := app.DeleteDraftComment(0, 0, "only")
	require.NoError(t, err)
	assert.False(t, state.HasPending)
	assert.True(t, f.deletedReview)
	assert.Nil(t, app.synced)
}

func TestDeleteDraftComment_LastDraftOfSyncedReviewUnreadable_KeepsTheDraft(t *testing.T) {
	f, app := newFakeReviewGitHub(t, &fakeThread{id: "T1", path: "a.go", line: 3, comments: []fakeComment{{"C1", "only", 9}}})
	draftBodies(t, app)
	f.failRead = f.reads + 1

	_, err := app.DeleteDraftComment(0, 0, "only")
	require.ErrorContains(t, err, "github:")
	assert.False(t, f.deletedReview)
	assert.Equal(t, []string{"only"}, draftBodies(t, app))
}

func TestDeleteDraftComment_LastDraftOfSyncedReviewNowHoldingCommentsGituraCantShow_KeepsEverything(t *testing.T) {
	f, app := newFakeReviewGitHub(t, &fakeThread{id: "T1", path: "a.go", line: 3, comments: []fakeComment{{"C1", "only", 9}}})
	draftBodies(t, app)
	f.edit(func() {
		f.threads[0].comments = append(f.threads[0].comments, fakeComment{"C2", "my reply on github.com", 9})
	})

	_, err := app.DeleteDraftComment(0, 0, "only")
	require.ErrorContains(t, err, "conflict:")
	assert.False(t, f.deletedReview, "a reply gitura can't show must not be discarded with the review")
	assert.Equal(t, []string{"only"}, draftBodies(t, app))
}

func TestSubmitReview_SyncedReviewSubmittedOnGitHubAfterAnAddOfUnknownOutcome_DoesNotKeepThatDraft(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 7, Side: "RIGHT", Body: "new", HeadSHA: "sha"})
	require.NoError(t, err)
	_, err = app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "edited")
	require.NoError(t, err)
	f.fail["addPullRequestReviewThread"] = "after"
	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "502")
	f.edit(func() { f.state = "COMMENTED" })

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorIs(t, err, errSyncedSubmitted)
	assert.Empty(t, draftBodies(t, app), "the add and the edit both reached GitHub and went out with the review")
}

func TestSyncPendingReview_SyncedReviewWithNoDraftsLeft_StaysPendingWithoutReadingGitHubAgain(t *testing.T) {
	_, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	app.pendingComments = nil // as after a submit posted the last drafts to submodule PRs, then failed

	state, err := app.SyncPendingReview()
	require.NoError(t, err)
	assert.True(t, state.HasPending)
	assert.Empty(t, state.Comments, "comments deleted here are not restored from GitHub")
}

func TestSyncPendingReview_AdoptsAnOrphanedReview_NoLongerAnOrphan(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	app.orphans = []orphanReview{{"o", "r", 1, 9}}
	draftBodies(t, app)

	_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.NoError(t, err)
	assert.False(t, f.deletedReview)
	assert.Equal(t, "COMMENT", f.submitted["event"])
}

func TestSubmitReview_EarlierSubmitOfSyncedReviewWentThroughWithDraftsAddedSince_KeepsThemForANewReview(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	f.eventsFail, f.eventsApplied, f.failRead = 1, true, 2
	_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	var u *uncertainError
	require.ErrorAs(t, err, &u)
	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 7, Side: "RIGHT", Body: "later", HeadSHA: "sha"})
	require.NoError(t, err)

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "conflict: your earlier review did go through")
	assert.Nil(t, app.synced)
	assert.Equal(t, []string{"later"}, draftBodies(t, app))
	assert.Empty(t, app.pendingComments[0].RemoteID)
}

func TestDeleteDraftComment_LastDraftOfSyncedReviewWhoseDeleteFailed_RetryReadsGitHubFirst(t *testing.T) {
	f, app := newFakeReviewGitHub(t, &fakeThread{id: "T1", path: "a.go", line: 3, comments: []fakeComment{{"C1", "only", 9}}})
	draftBodies(t, app)
	f.failDelete = true

	_, err := app.DeleteDraftComment(0, 0, "only")
	require.ErrorContains(t, err, "502")
	require.NotNil(t, app.synced)
	assert.Empty(t, app.orphans, "still synced, it is no orphan for a submit to delete")

	f.edit(func() {
		f.failDelete = false
		f.threads = append(f.threads, &fakeThread{id: "T2", path: "a.go", line: 4, comments: []fakeComment{{"C2", "added by an agent", 9}}})
	})
	_, err = app.DeleteDraftComment(0, 0, "only")
	require.ErrorIs(t, err, errSyncedChangedKept)
	assert.False(t, f.deletedReview)
	assert.Equal(t, []string{"added by an agent"}, draftBodies(t, app))
}

func TestSubmitReview_SyncedReviewSubmittedOnGitHubWithAReplyToAnAddOfUnknownOutcome_DoesNotKeepThatDraft(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 7, Side: "RIGHT", Body: "new", HeadSHA: "sha"})
	require.NoError(t, err)
	f.fail["addPullRequestReviewThread"] = "after"
	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "502")
	f.edit(func() {
		// A reply in a thread the review starts is a comment a draft can't hold.
		added := f.threads[len(f.threads)-1]
		added.comments = append(added.comments, fakeComment{"CR", "my reply on github.com", 9})
		f.state = "COMMENTED"
	})

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorIs(t, err, errSyncedSubmitted)
	assert.Empty(t, draftBodies(t, app), "the add reached GitHub and went out with the review")
}

func TestSubmitReview_SyncedReviewSubmittedOnGitHubWithAnotherVerdictWhileOurSubmitFailed_ReportsItSubmittedThere(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "edited")
	require.NoError(t, err)
	f.eventsFail, f.otherSubmit = 1, "APPROVED"

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "502", "another client's approval is not this submit going through")

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorIs(t, err, errSyncedSubmitted)
	assert.Nil(t, app.synced)
	assert.Empty(t, draftBodies(t, app), "the edit reached GitHub before the other client submitted the review")
}

func TestSubmitReview_SyncedSubmitOfUnknownOutcomeThenFoundSubmittedWithAnotherVerdict_ReportsItSubmittedThere(t *testing.T) {
	f, app := newFakeReviewGitHub(t, syncedThreads()...)
	draftBodies(t, app)
	_, err := app.UpdateDraftComment(0, draftAt(t, app, "edit me"), "edit me", "edited")
	require.NoError(t, err)
	f.eventsFail, f.otherSubmit, f.failRead = 1, "APPROVED", 2

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	var u *uncertainError
	require.ErrorAs(t, err, &u)

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorIs(t, err, errSyncedSubmitted)
	assert.Nil(t, app.synced)
	assert.Empty(t, draftBodies(t, app), "the edit reached GitHub before the other client submitted the review")
}
