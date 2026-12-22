package review

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
	"app/internal/unidiff"
)

func TestDraftInHunks_LinesAndRanges_TrueOnlyInsideOneHunk(t *testing.T) {
	hunks := unidiff.ParseHunks("@@ -1,3 +1,4 @@\n a\n+b\n c\n d\n@@ -20,2 +21,2 @@\n-x\n+y\n z")
	cases := []struct {
		name string
		d    model.DraftCommentDTO
		want bool
	}{
		{"right line in first hunk", model.DraftCommentDTO{Line: 4, Side: "RIGHT"}, true},
		{"right line between hunks", model.DraftCommentDTO{Line: 5, Side: "RIGHT"}, false},
		{"left line in second hunk", model.DraftCommentDTO{Line: 21, Side: "LEFT"}, true},
		{"left line past second hunk", model.DraftCommentDTO{Line: 22, Side: "LEFT"}, false},
		{"range in one hunk", model.DraftCommentDTO{StartLine: 1, StartSide: "RIGHT", Line: 3, Side: "RIGHT"}, true},
		{"range across hunks", model.DraftCommentDTO{StartLine: 3, StartSide: "RIGHT", Line: 21, Side: "RIGHT"}, false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, draftInHunks(c.d, hunks), c.name)
	}
}

func TestFoldComments_LineRangeFileMultilineBodyAndSharedPath_FormatsOneBulletEachNamingItsRepo(t *testing.T) {
	got := withFolded("lgtm", []model.DraftCommentDTO{
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 12, Side: "RIGHT", Body: "one"},
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", StartLine: 10, Line: 12, Side: "LEFT", Body: "two\nlines"},
		{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Body: "whole"},
		{Submodule: "lib/nest", Bump: "..new", Path: "lib/nest/a.txt", Line: 12, Side: "RIGHT", Body: "nested"},
		{Submodule: "lib", Bump: "..new", Path: "lib/nest", Pointer: true, Line: 1, Side: "RIGHT", Body: "bump"},
	})
	assert.Equal(t, "lgtm\n\n**Comments on submodule files**\n"+
		"\n- `lib/a.txt` (submodule lib) L12 — one"+
		"\n- `lib/a.txt` (submodule lib) L10–12 (old) — two\n  lines"+
		"\n- `lib/b.txt` (submodule lib) file — whole"+
		"\n- `lib/nest/a.txt` (submodule lib/nest) L12 — nested"+
		"\n- `lib/nest` (pointer, in submodule lib) L1 — bump", got)
	assert.Equal(t, "body", withFolded("body", nil))
}

func TestSubmitReview_SubmoduleDrafts_PostsToSubmodulePROnceAndFoldsTheRest(t *testing.T) {
	var subReviews, parentReviews []map[string]any
	parentFails := true
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		var body map[string]any
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/repos/so/sr/pulls/5/reviews":
			subReviews = append(subReviews, body)
			_, _ = w.Write([]byte(`{"id":7,"html_url":"https://sub/review"}`))
		case "/repos/o/r/pulls/1/reviews":
			parentReviews = append(parentReviews, body)
			if parentFails {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{"id":9,"html_url":"https://parent/review"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	app.pendingComments = []model.DraftCommentDTO{
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "in PR diff"},
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 50, Side: "RIGHT", Body: "outside hunks"},
		{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "not in PR"},
		{Path: "a.go", Line: 3, Side: "RIGHT", Body: "parent"},
	}

	req := model.ReviewSubmitRequest{Verdict: "APPROVE", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}
	_, err := app.SubmitReview(shown(t, app, req))
	require.Error(t, err)
	assert.Len(t, app.pendingComments, 3, "posted drafts leave, folded ones stay for the retry")
	parentFails = false
	res, err := app.SubmitReview(shown(t, app, req))
	require.NoError(t, err)

	require.Len(t, subReviews, 1, "a retry must not post the submodule review again")
	assert.Equal(t, "COMMENT", subReviews[0]["event"])
	assert.Equal(t, "new", subReviews[0]["commit_id"])
	assert.Equal(t, []any{map[string]any{"path": "a.txt", "body": "in PR diff", "line": 2.0, "side": "RIGHT"}}, subReviews[0]["comments"])

	last := parentReviews[len(parentReviews)-1]
	assert.Equal(t, []any{map[string]any{"path": "a.go", "body": "parent", "line": 3.0, "side": "RIGHT"}}, last["comments"])
	assert.Contains(t, last["body"], "- `lib/a.txt` (submodule lib) L50 — outside hunks")
	assert.Contains(t, last["body"], "- `lib/b.txt` (submodule lib) L1 — not in PR")
	assert.Equal(t, model.ReviewSubmitResult{
		ReviewID: 9, HTMLURL: "https://parent/review",
		SubmoduleReviewURLs: []string{"https://sub/review"}, FoldedComments: 2,
	}, res)
	assert.Empty(t, app.pendingComments)
}

func TestPostImmediateComment_SubmoduleFileOutsidePRDiff_PostsFoldedConversationComment(t *testing.T) {
	var path string
	var body map[string]any
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":1}`))
	})

	_, err := app.PostImmediateComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "hm"})
	require.NoError(t, err)
	assert.Equal(t, "/repos/o/r/issues/1/comments", path)
	assert.Equal(t, "**Comments on submodule files**\n\n- `lib/b.txt` (submodule lib) L1 — hm", body["body"])

	_, err = app.PostImmediateComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "ok"})
	require.NoError(t, err)
	assert.Equal(t, "/repos/so/sr/pulls/5/comments", path)
	assert.Equal(t, "a.txt", body["path"])
	assert.Equal(t, "new", body["commit_id"])
}

// recordReviews answers every review POST, recording its body by URL path.
func recordReviews(t *testing.T, got map[string][]map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		got[r.URL.Path] = append(got[r.URL.Path], body)
		_, _ = w.Write([]byte(`{"id":7,"html_url":"https://review"}`))
	}
}

func TestSubmitReview_SubmoduleReviewChoice_PostsItsVerdictAndText(t *testing.T) {
	for _, verdict := range []string{"APPROVE", "REQUEST_CHANGES"} {
		got := map[string][]map[string]any{}
		app := subApp(t, recordReviews(t, got))
		app.pendingComments = subDrafts()

		_, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{
			{Path: "lib", Mode: "review", Verdict: verdict, Body: "Looks fine."},
		}}))
		require.NoError(t, err)

		sub := got["/repos/so/sr/pulls/5/reviews"]
		require.Len(t, sub, 1, verdict)
		assert.Equal(t, verdict, sub[0]["event"])
		assert.Equal(t, "Looks fine.", sub[0]["body"])
		assert.Contains(t, got["/repos/o/r/pulls/1/reviews"][0]["body"], "- `lib/b.txt` (submodule lib) L1 — not in PR")
	}
}

func TestSubmitReview_SubmoduleFoldChoice_AddsAllItsDraftsToTheReviewBody(t *testing.T) {
	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	app.pendingComments = subDrafts()

	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "fold"}}}))
	require.NoError(t, err)

	assert.Empty(t, got["/repos/so/sr/pulls/5/reviews"])
	body := got["/repos/o/r/pulls/1/reviews"][0]["body"]
	assert.Contains(t, body, "- `lib/a.txt` (submodule lib) L2 — in PR diff")
	assert.Contains(t, body, "- `lib/b.txt` (submodule lib) L1 — not in PR")
	assert.Equal(t, 2, res.FoldedComments)
	assert.Empty(t, res.SubmoduleReviewURLs)
}

func TestSubmitReview_InvalidChoice_ReturnsValidationErrorWithoutPosting(t *testing.T) {
	cases := map[string]model.ReviewSubmitRequest{
		"parent verdict":           {Verdict: "LGTM"},
		"unknown path":             {Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "other", Mode: "fold"}}},
		"unknown mode":             {Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "skip"}}},
		"comments on unknown path": {Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "other", Mode: "comments"}}},
		"unknown verdict": {Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{
			{Path: "lib", Mode: "review", Verdict: "MERGE"},
		}},
	}
	for name, req := range cases {
		got := map[string][]map[string]any{}
		app := subApp(t, recordReviews(t, got))
		app.pendingComments = subDrafts()

		_, err := app.SubmitReview(shown(t, app, req))
		require.ErrorContains(t, err, "validation:", name)
		assert.Empty(t, got, name)
		assert.Len(t, app.pendingComments, 2, name)
	}
}

func TestSubmoduleDrafts_DraftsOnSubmoduleFiles_CountsWhereEachGoes(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	app.pendingComments = append(subDrafts(), model.DraftCommentDTO{Path: "a.go", Line: 1, Side: "RIGHT", Body: "parent"})

	got, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", PR: "so/sr#5", ToPR: 1, Folded: 1}}, got)

	app.prSubmodules["lib"].from = "older"
	got, err = app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, 2, got[0].Folded, "drafts on another bump all fold")
}

func TestSubmoduleDrafts_OnlyParentDrafts_ReturnsEmpty(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	app.pendingComments = []model.DraftCommentDTO{{Path: "a.go", Line: 1, Side: "RIGHT", Body: "parent"}}

	got, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSubmitReview_SubmoduleCommentsChoice_PostsEachDraftAloneWithoutAReview(t *testing.T) {
	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	app.pendingComments = append(subDrafts(), model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Body: "whole file"})

	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "comments"}}}))
	require.NoError(t, err)

	assert.Empty(t, got["/repos/so/sr/pulls/5/reviews"])
	assert.Equal(t, []map[string]any{
		{"path": "a.txt", "body": "in PR diff", "commit_id": "new", "line": 2.0, "side": "RIGHT"},
		{"path": "a.txt", "body": "whole file", "commit_id": "new", "subject_type": "file"},
	}, got["/repos/so/sr/pulls/5/comments"])
	assert.Contains(t, got["/repos/o/r/pulls/1/reviews"][0]["body"], "- `lib/b.txt` (submodule lib) L1 — not in PR")
	assert.Len(t, res.SubmoduleCommentURLs, 2)
	assert.Equal(t, 1, res.FoldedComments)
}

func TestSubmitReview_SubmoduleCommentsFailPartWay_RetryPostsOnlyTheRest(t *testing.T) {
	posted := map[string]int{}
	failBody, parentFails := "second", true
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[]`)) // nothing went through despite the 502
			return
		}
		var body map[string]any
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch {
		case r.URL.Path == "/repos/so/sr/pulls/5/comments" && body["body"] == failBody:
			failBody = ""
			w.WriteHeader(http.StatusBadGateway)
			return
		case r.URL.Path == "/repos/o/r/pulls/1/reviews" && parentFails:
			parentFails = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		posted[fmt.Sprint(r.URL.Path, " ", body["body"])]++
		_, _ = w.Write([]byte(`{"id":7,"html_url":"https://x"}`))
	})
	app.pendingComments = []model.DraftCommentDTO{
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "first"},
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 3, Side: "RIGHT", Body: "second"},
		{Path: "a.go", Line: 1, Side: "RIGHT", Body: "parent"},
	}
	req := model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "comments"}}}

	_, err := app.SubmitReview(shown(t, app, req))
	require.ErrorContains(t, err, "so/sr#5")
	assert.Len(t, app.pendingComments, 2, "the posted comment leaves the drafts")
	_, err = app.SubmitReview(shown(t, app, req))
	require.Error(t, err, "the parent review fails after the second comment went through")
	res, err := app.SubmitReview(shown(t, app, req))
	require.NoError(t, err)

	assert.Equal(t, map[string]int{
		"/repos/so/sr/pulls/5/comments first":  1,
		"/repos/so/sr/pulls/5/comments second": 1,
		"/repos/o/r/pulls/1/reviews ":          1,
	}, posted)
	assert.Len(t, res.SubmoduleCommentURLs, 2)
	assert.Empty(t, app.pendingComments)
}

func TestSubmitReview_SubmodulePendingCreateAnswers5xx_RetryDeletesTheOrphanAndPostsOnce(t *testing.T) {
	var deleted []string
	threads, submits, orphan, failed := 0, 0, false, false
	fakeGraphQL(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		if strings.Contains(string(body), "addPullRequestReviewThread") {
			threads++
			_, _ = w.Write([]byte(`{"data":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[{"diffSide":"RIGHT","originalLine":2,"subjectType":"LINE","comments":{"nodes":[{"body":"in PR diff","path":"a.txt","pullRequestReview":{"databaseId":9}}]}}]}}}}}`))
	})
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/so/sr/pulls/5/reviews":
			switch {
			case orphan:
				w.WriteHeader(http.StatusUnprocessableEntity)
			case !failed:
				failed, orphan = true, true
				w.WriteHeader(http.StatusBadGateway)
			default:
				_, _ = w.Write([]byte(`{"id":10,"node_id":"PRR_10"}`))
			}
		case r.Method == http.MethodGet && r.URL.Path == "/repos/so/sr/pulls/5/reviews" && !orphan:
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/so/sr/pulls/5/reviews":
			_, _ = w.Write([]byte(`[{"id":9,"state":"PENDING","commit_id":"new"}]`))
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/so/sr/pulls/5/reviews/9":
			deleted, orphan = append(deleted, r.URL.Path), false
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/so/sr/pulls/5/reviews/10/events":
			submits++
			_, _ = w.Write([]byte(`{"id":10,"html_url":"https://sub/review"}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.pendingComments = []model.DraftCommentDTO{
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "in PR diff"},
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Body: "whole file"},
	}

	req := model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}
	_, err := app.SubmitReview(shown(t, app, req))
	require.ErrorContains(t, err, "so/sr#5")
	res, err := app.SubmitReview(shown(t, app, req))
	require.NoError(t, err)

	assert.Equal(t, []string{"/repos/so/sr/pulls/5/reviews/9"}, deleted)
	assert.Equal(t, 1, threads)
	assert.Equal(t, 1, submits)
	assert.Equal(t, []string{"https://sub/review"}, res.SubmoduleReviewURLs)
	assert.Empty(t, app.orphans)
}

func TestSubmitReview_MixedSubmoduleModesFailPartWay_RetryPostsEachOnceAndFoldsOnce(t *testing.T) {
	posted := map[string]int{}
	var parentBody string
	failBody, parentFails := "second", true
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[]`)) // nothing went through despite the 502
			return
		}
		var body map[string]any
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch {
		case r.URL.Path == "/repos/so2/sr2/pulls/6/comments" && body["body"] == failBody:
			failBody = ""
			w.WriteHeader(http.StatusBadGateway)
			return
		case r.URL.Path == "/repos/o/r/pulls/1/reviews" && parentFails:
			parentFails = false
			w.WriteHeader(http.StatusBadGateway)
			return
		case r.URL.Path == "/repos/o/r/pulls/1/reviews":
			parentBody = fmt.Sprint(body["body"])
		}
		posted[fmt.Sprint(r.URL.Path, " ", body["event"], " ", body["body"])]++
		_, _ = w.Write([]byte(`{"id":7,"html_url":"https://x"}`))
	})
	addSub(app, "lib2", "so2", "sr2", 6)
	addSub(app, "lib3", "so3", "sr3", 7)
	app.pendingComments = []model.DraftCommentDTO{
		{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "reviewed"},
		{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "not in lib PR"},
		{Submodule: "lib2", Bump: "..new", Path: "lib2/a.txt", Line: 2, Side: "RIGHT", Body: "first"},
		{Submodule: "lib2", Bump: "..new", Path: "lib2/a.txt", Line: 3, Side: "RIGHT", Body: "second"},
		{Submodule: "lib3", Path: "lib3/a.txt", Line: 2, Side: "RIGHT", Body: "folded by choice"},
		{Path: "a.go", Line: 1, Side: "RIGHT", Body: "parent"},
	}
	req := model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "summary", Submodules: []model.SubmoduleReviewChoice{
		{Path: "lib", Mode: "review", Verdict: "APPROVE"},
		{Path: "lib2", Mode: "comments"},
		{Path: "lib3", Mode: "fold"},
	}}

	_, err := app.SubmitReview(shown(t, app, req))
	require.ErrorContains(t, err, "so2/sr2#6")
	_, err = app.SubmitReview(shown(t, app, req))
	require.Error(t, err, "the parent review fails after the last submodule comment went through")
	res, err := app.SubmitReview(shown(t, app, req))
	require.NoError(t, err)

	assert.Equal(t, map[string]int{
		"/repos/so/sr/pulls/5/reviews APPROVE ":            1,
		"/repos/so2/sr2/pulls/6/comments <nil> first":      1,
		"/repos/so2/sr2/pulls/6/comments <nil> second":     1,
		"/repos/o/r/pulls/1/reviews COMMENT " + parentBody: 1,
	}, posted)
	assert.Equal(t, 1, strings.Count(parentBody, "- `lib/b.txt` (submodule lib) L1 — not in lib PR"))
	assert.Equal(t, 1, strings.Count(parentBody, "- `lib3/a.txt` (submodule lib3) L2 — folded by choice"))
	assert.Equal(t, 1, strings.Count(parentBody, "**Comments on submodule files**"))
	assert.Equal(t, model.ReviewSubmitResult{
		ReviewID: 7, HTMLURL: "https://x", FoldedComments: 2,
		SubmoduleReviewURLs: []string{"https://x"}, SubmoduleCommentURLs: []string{"https://x", "https://x"},
	}, res)
	assert.Empty(t, app.pendingComments)
}

func TestSubmitReview_SubmoduleFileDraftWithVerdict_SubmitsVerdictAndBodyAfterFileThread(t *testing.T) {
	for _, verdict := range []string{"APPROVE", "REQUEST_CHANGES"} {
		t.Run(verdict, func(t *testing.T) {
			var created, submitted map[string]any
			var thread map[string]any
			fakeGraphQL(t, func(w http.ResponseWriter, r *http.Request) {
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&thread)) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				_, _ = w.Write([]byte(`{"data":{}}`))
			})
			app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					_, _ = w.Write([]byte(`[]`)) // no pending review before the create
					return
				}
				var body map[string]any
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch r.URL.Path {
				case "/repos/so/sr/pulls/5/reviews":
					created = body
					_, _ = w.Write([]byte(`{"id":10,"node_id":"PRR_10"}`))
				case "/repos/so/sr/pulls/5/reviews/10/events":
					submitted = body
					_, _ = w.Write([]byte(`{"id":10,"html_url":"https://sub/review"}`))
				default:
					w.WriteHeader(http.StatusTeapot)
				}
			})
			app.pendingComments = []model.DraftCommentDTO{{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Body: "whole file"}}

			res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{
				{Path: "lib", Mode: "review", Verdict: verdict, Body: "Looks fine."},
			}}))
			require.NoError(t, err)

			assert.NotContains(t, created, "event")
			assert.Equal(t, map[string]any{"reviewID": "PRR_10", "path": "a.txt", "body": "whole file"}, thread["variables"])
			assert.Equal(t, map[string]any{"event": verdict, "body": "Looks fine."}, submitted)
			assert.Equal(t, []string{"https://sub/review"}, res.SubmoduleReviewURLs)
		})
	}
}

func TestSubmitReview_SubmoduleWithoutChoice_FoldsItsDrafts(t *testing.T) {
	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	app.pendingComments = subDrafts()

	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT"}))
	require.NoError(t, err)

	assert.Empty(t, got["/repos/so/sr/pulls/5/reviews"])
	assert.Contains(t, got["/repos/o/r/pulls/1/reviews"][0]["body"], "- `lib/a.txt` (submodule lib) L2 — in PR diff")
	assert.Equal(t, 2, res.FoldedComments)
}

func TestSubmitReview_BumpGoneSinceDraft_FoldsDraftInsteadOfParentComment(t *testing.T) {
	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	_, err := app.AddDraftComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "in PR diff"})
	require.NoError(t, err)
	assert.Equal(t, "lib", app.pendingComments[0].Submodule)

	app.prSubmodules, app.prSubmoduleOf = map[string]*prSubmodule{}, map[*github.CommitFile]*prSubmodule{} // force-push dropped the bump
	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{}}))
	require.NoError(t, err)

	parent := got["/repos/o/r/pulls/1/reviews"][0]
	assert.Empty(t, parent["comments"])
	assert.Contains(t, parent["body"], "- `lib/a.txt` (submodule lib) L2 — in PR diff")
	assert.Equal(t, 1, res.FoldedComments)
}

func TestSubmitReview_EmptyParentReview_ReturnsValidationErrorBeforePosting(t *testing.T) {
	routed := []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}
	cases := map[string]struct {
		verdict string
		choices []model.SubmoduleReviewChoice
		drafts  []model.DraftCommentDTO
	}{
		"request changes, all routed": {"REQUEST_CHANGES", routed, subDrafts()[:1]},
		"comment, nothing at all":     {"COMMENT", nil, nil},
	}
	for name, c := range cases {
		got := map[string][]map[string]any{}
		app := subApp(t, recordReviews(t, got))
		app.pendingComments = c.drafts

		_, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: c.verdict, Submodules: c.choices}))
		require.ErrorContains(t, err, "validation:", name)
		assert.Empty(t, got, name)
	}
}

func TestSubmitReview_VerdictOnOwnSubmodulePR_ReturnsValidationError(t *testing.T) {
	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	app.prSubmodules["lib"].pr.User = &github.User{Login: new("me")}
	app.pendingComments = subDrafts()

	_, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "APPROVE"}}}))
	require.ErrorContains(t, err, "validation: so/sr#5 is your own pull request")
	assert.Empty(t, got)
	drafts, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.True(t, drafts[0].OwnPR)
}

func TestSubmitReview_UserPendingReviewOnSubmodulePR_NamesItAndDeletesNothing(t *testing.T) {
	var deleted bool
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		deleted = deleted || r.Method == http.MethodDelete
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Unprocessable Entity","errors":["User can only have one pending review per pull request"]}`))
	})
	app.pendingComments = subDrafts()

	_, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}))
	require.EqualError(t, err, "github: you already have a pending review on so/sr#5; submit or discard it on GitHub")
	assert.False(t, deleted)
}

func TestDiscardPendingReview_RememberedPendingReviews_DeletesOnlyThoseStillPending(t *testing.T) {
	for name, tc := range map[string]struct {
		status  int
		state   string
		deleted int
		wantErr bool
	}{
		"still pending":   {http.StatusOK, "PENDING", 3, false},
		"submitted since": {http.StatusOK, "COMMENTED", 0, false},
		"gone":            {http.StatusNotFound, "", 0, false},
		"lookup fails":    {http.StatusBadGateway, "", 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			var deleted []string
			app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					deleted = append(deleted, r.URL.Path)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"state":"` + tc.state + `"}`))
			})
			app.pendingComments = subDrafts()
			app.pendingReviewID = 8
			app.orphans = []orphanReview{{"so", "sr", 5, 9}}
			app.uncertain = map[int64]*uncertainError{1: {pending: &orphanReview{"so", "sr", 5, 10}}}
			app.subReviewURLs, app.subCommentURLs = []string{"r"}, []string{"c"}

			err := app.DiscardPendingReview(0)

			assert.Len(t, deleted, tc.deleted)
			if tc.wantErr {
				require.ErrorContains(t, err, "github: check pending review")
				assert.ElementsMatch(t, []orphanReview{{"o", "r", 1, 8}, {"so", "sr", 5, 9}, {"so", "sr", 5, 10}}, app.rememberedPending(), "kept for the next discard or submit")
				assert.Equal(t, subDrafts(), app.pendingComments)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, app.rememberedPending())
			assert.Empty(t, app.subReviewURLs)
			assert.Empty(t, app.subCommentURLs)
			assert.Empty(t, app.pendingComments)
		})
	}
}

func TestCheckSubmoduleChoices_ReviewForSubmoduleWithoutPR_ReturnsValidationError(t *testing.T) {
	for name, path := range map[string]string{"bump without an open PR": "lib", "bump gone from the PR": "gone"} {
		for _, verdict := range reviewVerdicts {
			app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
			app.prSubmodules["lib"].pr = nil
			app.pendingComments = []model.DraftCommentDTO{{Submodule: "gone", Path: "gone/a.txt", Body: "x"}}

			err := app.checkSubmoduleChoices([]model.SubmoduleReviewChoice{{Path: path, Mode: "review", Verdict: verdict}})

			require.ErrorContains(t, err, "validation: submodule "+path+" has no open pull request", name+" "+verdict)
		}
	}
}

func TestSubmitReview_SubmoduleReviewAnswers5xxButWasPosted_RecordsItWithoutReposting(t *testing.T) {
	posts := 0
	now := time.Now().UTC().Format(time.RFC3339)
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/so/sr/pulls/5/reviews":
			posts++
			w.WriteHeader(http.StatusBadGateway)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/so/sr/pulls/5/reviews":
			_, _ = w.Write([]byte(`[
				{"id":6,"state":"COMMENTED","user":{"login":"me"},"commit_id":"new","body":"","submitted_at":"2020-01-01T00:00:00Z"},
				{"id":7,"state":"COMMENTED","user":{"login":"me"},"commit_id":"new","body":"","submitted_at":"` + now + `","html_url":"https://sub/review"}]`))
		case r.URL.Path == "/repos/so/sr/pulls/5/reviews/7/comments":
			_, _ = w.Write([]byte(`[{"path":"a.txt","line":2,"side":"RIGHT","body":"in PR diff"}]`))
		case r.URL.Path == "/repos/o/r/pulls/1/reviews":
			_, _ = w.Write([]byte(`{"id":9,"html_url":"https://parent/review"}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.pendingComments = subDrafts()

	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}))
	require.NoError(t, err)
	assert.Equal(t, 1, posts)
	assert.Equal(t, []string{"https://sub/review"}, res.SubmoduleReviewURLs, "the older look-alike review is not it")
	assert.Equal(t, 1, res.FoldedComments)
}

func TestSubmitReview_SubmoduleCommentConnectionDrops_AdoptsTheCommentGitHubCreated(t *testing.T) {
	// Atomic: an aborted handler gives the client no happens-before edge to read it after.
	var posts atomic.Int32
	now := time.Now().UTC().Format(time.RFC3339)
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/so/sr/pulls/5/comments":
			posts.Add(1)
			panic(http.ErrAbortHandler) // no response at all
		case r.Method == http.MethodGet && r.URL.Path == "/repos/so/sr/pulls/5/comments":
			assert.NotEmpty(t, r.URL.Query().Get("since"))
			_, _ = w.Write([]byte(`[
				{"user":{"login":"other"},"path":"a.txt","body":"in PR diff","commit_id":"new","line":2,"side":"RIGHT","created_at":"` + now + `","html_url":"https://not/mine"},
				{"user":{"login":"me"},"path":"a.txt","body":"in PR diff","commit_id":"new","line":2,"side":"RIGHT","created_at":"` + now + `","html_url":"https://sub/comment"}]`))
		case r.URL.Path == "/repos/o/r/pulls/1/reviews":
			_, _ = w.Write([]byte(`{"id":9}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.pendingComments = subDrafts()

	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "comments"}}}))
	require.NoError(t, err)
	assert.Equal(t, int32(1), posts.Load())
	assert.Equal(t, []string{"https://sub/comment"}, res.SubmoduleCommentURLs)
}

func TestPostImmediateComment_FoldedCommentAnswers5xxButWasPosted_ReturnsIt(t *testing.T) {
	want := "**Comments on submodule files**\n\n- `lib/b.txt` (submodule lib) L1 — hm"
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		body, err := json.Marshal(want)
		require.NoError(t, err)
		_, _ = w.Write([]byte(`[{"id":3,"user":{"login":"me"},"created_at":"` + time.Now().UTC().Format(time.RFC3339) + `","body":` + string(body) + `}]`))
	})

	got, err := app.PostImmediateComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "hm"})
	require.NoError(t, err)
	assert.Equal(t, int64(3), got.ID)
}

func TestSubmitReview_SubmoduleCommentsWithUserPendingReview_NamesIt(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Unprocessable Entity","errors":["User can only have one pending review per pull request"]}`))
	})
	app.pendingComments = subDrafts()

	_, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "comments"}}}))
	require.EqualError(t, err, "github: you already have a pending review on so/sr#5; submit or discard it on GitHub")
}

func TestAddDraftComment_SubmoduleNotHoldingThatFile_ReturnsValidationError(t *testing.T) {
	app := addedSubApp(t)
	for _, d := range []model.DraftCommentDTO{
		{Submodule: "nope", Path: "lib/a.txt", Line: 1, Side: "RIGHT", Body: "x"},
		{Submodule: "lib", Bump: "..new", Path: "lib/zzz.txt", Line: 1, Side: "RIGHT", Body: "x"},
	} {
		_, err := app.AddDraftComment(d)
		require.ErrorContains(t, err, "validation:")
		_, err = app.PostImmediateComment(d)
		require.ErrorContains(t, err, "validation:")
	}
	assert.Empty(t, app.pendingComments)
}

func TestAddDraftComment_SubmoduleRangeChangedSinceFormOpened_ReturnsConflict(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	app.prSubmodules["lib"].rng = "aaa..bbb"
	stale := model.DraftCommentDTO{Submodule: "lib", Range: "aaa..ccc", Path: "lib/a.txt", Line: 1, Side: "RIGHT", Body: "x"}
	_, err := app.AddDraftComment(stale)
	require.ErrorContains(t, err, "conflict:")
	_, err = app.PostImmediateComment(stale)
	require.ErrorContains(t, err, "conflict:")
	assert.Empty(t, app.pendingComments)

	stale.Range = "aaa..bbb"
	_, err = app.AddDraftComment(stale)
	require.NoError(t, err)
}

func TestAddDraftComment_SubmoduleBumpNoLongerChangesFileAndRangeStale_ReturnsConflict(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	app.prSubmodules["lib"].rng = "aaa..bbb"
	for name, path := range map[string]string{"file gone": "lib/gone.txt", "submodule gone": ""} {
		d := model.DraftCommentDTO{Submodule: "lib", Range: "aaa..ccc", Path: "lib/gone.txt", Line: 1, Side: "RIGHT", Body: "x"}
		if path == "" {
			d.Submodule, d.Path = "gone", "gone/a.txt"
		}
		_, err := app.AddDraftComment(d)
		require.ErrorContains(t, err, "conflict:", name)
	}
}

func TestSubmitReview_ParentHeadMovedBumpUnchanged_SendsDraftToSubmodulePR(t *testing.T) {
	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	app.pendingComments, app.pendingHeadSHA = subDrafts()[:1], "sha"
	app.prCache.HeadSHA = "moved"

	drafts, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", PR: "so/sr#5", ToPR: 1}}, drafts)
	_, err = app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "x", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}))

	require.NoError(t, err)
	require.Len(t, got["/repos/so/sr/pulls/5/reviews"], 1)
	assert.NotContains(t, got["/repos/o/r/pulls/1/reviews"][0]["body"], "in PR diff")
}

func TestSubmitReview_SubmoduleReviewSubmitAnswers5xxButWentThrough_KeepsIt(t *testing.T) {
	var deleted bool
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"data":{}}`)) })
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete:
			deleted = true
		case r.URL.Path == "/repos/so/sr/pulls/5/reviews" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/so/sr/pulls/5/reviews":
			_, _ = w.Write([]byte(`{"id":10,"node_id":"PRR_10"}`))
		case r.URL.Path == "/repos/so/sr/pulls/5/reviews/10/events":
			w.WriteHeader(http.StatusGatewayTimeout)
		case r.URL.Path == "/repos/so/sr/pulls/5/reviews/10":
			_, _ = w.Write([]byte(`{"id":10,"state":"COMMENTED","html_url":"https://sub/review"}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.pendingComments = []model.DraftCommentDTO{{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Body: "whole file"}}

	res, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}))
	require.NoError(t, err)
	assert.False(t, deleted)
	assert.Equal(t, []string{"https://sub/review"}, res.SubmoduleReviewURLs)
}

func TestPostImmediateComment_SubmodulePRWithUserPendingReview_NamesIt(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Unprocessable Entity","errors":["User can only have one pending review per pull request"]}`))
	})

	_, err := app.PostImmediateComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "x"})
	require.EqualError(t, err, "github: you already have a pending review on so/sr#5; submit or discard it on GitHub")
}

func TestSubmitReview_SubmodulePRClosedOrMovedSinceLoad_PostsNothingAndFoldsItsDrafts(t *testing.T) {
	for name, pr := range map[string]string{
		"closed":     `{"state":"closed","head":{"sha":"new"}}`,
		"head moved": `{"state":"open","head":{"sha":"newer"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/repos/so/sr/pulls/5" {
					_, _ = w.Write([]byte(pr))
					return
				}
				t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusTeapot)
			})
			app.pendingComments = subDrafts()
			app.prSubmodules["lib"].viewedUnknown = true

			_, err := app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "x", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}))

			require.ErrorContains(t, err, "conflict: so/sr#5")
			assert.Equal(t, subDrafts(), app.pendingComments)
			assert.False(t, app.prSubmodules["lib"].viewedUnknown, "no PR left to read Viewed marks from")
			got, err := app.SubmoduleDrafts(false)
			require.NoError(t, err)
			assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", Folded: 2}}, got)
		})
	}
}

func TestSubmoduleDrafts_DraftWrittenOnAnotherBumpOfTheSameHead_Folds(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	_, err := app.AddDraftComment(model.DraftCommentDTO{Submodule: "lib", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "in PR diff"})
	require.NoError(t, err)
	require.Equal(t, "..new", app.pendingComments[0].Bump)

	app.prSubmodules["lib"].from = "other" // the parent PR retargeted: same head, the bump starts elsewhere

	got, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", PR: "so/sr#5", Folded: 1, Outdated: 1}}, got)
}

// retargetedSubApp is subApp whose submodule PR #5, loaded at base b1, now reads base b2 with a diff whose
// left side no longer matches the bump's; posts counts what it is sent.
func retargetedSubApp(t *testing.T, posts *int) *Session {
	t.Helper()
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			*posts++
			_, _ = w.Write([]byte(`{"id":7,"html_url":"https://sub/posted"}`))
		case r.URL.Path == "/repos/so/sr/pulls/5":
			_, _ = w.Write([]byte(`{"number":5,"state":"open","head":{"sha":"new"},"base":{"sha":"b2"}}`))
		case r.URL.Path == "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"@@ -1,2 +1,3 @@\n a\n+b\n c"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prSubmodules["lib"].pr.Base = &github.PullRequestBranch{SHA: new("b1")}
	return app
}

func TestSubmitReview_SubmodulePRRetargeted_RechecksAnchorsAgainstItsNewDiff(t *testing.T) {
	for name, tc := range map[string]struct {
		draft   model.DraftCommentDTO
		wantErr string
		posts   int
	}{
		"left-side anchor no longer in its diff": {model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 1, Side: "LEFT", Body: "old"}, "conflict:", 0},
		"right-side anchor still in its diff":    {model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 2, Side: "RIGHT", Body: "new"}, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			posts := 0
			app := retargetedSubApp(t, &posts)
			app.pendingComments = []model.DraftCommentDTO{tc.draft}
			counted, err := app.SubmoduleDrafts(false)
			require.NoError(t, err)
			require.Equal(t, 1, counted[0].ToPR)

			_, err = app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "comments"}}}))

			assert.Equal(t, tc.posts, posts)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
			counted, err = app.SubmoduleDrafts(false)
			require.NoError(t, err)
			assert.Equal(t, 1, counted[0].Folded, "the dialog's next count matches what would be sent")
		})
	}
}

func TestPostImmediateComment_SubmodulePRRetargeted_RefusesAnchorNoLongerInItsDiff(t *testing.T) {
	posts := 0
	app := retargetedSubApp(t, &posts)

	_, err := app.PostImmediateComment(model.DraftCommentDTO{Submodule: "lib", Bump: "..new", Path: "lib/a.txt", Line: 1, Side: "LEFT", Body: "old"})

	require.ErrorContains(t, err, "conflict:")
	assert.Equal(t, 0, posts)
}

func TestSubmitReview_RoutingDiffersFromWhatTheDialogShowed_ReturnsConflictWithoutPosting(t *testing.T) {
	routed := func(pr string, toPR, folded int) []model.SubmoduleReviewChoice {
		return []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT", PR: pr, ToPR: toPR, Folded: folded}}
	}
	cases := map[string][]model.SubmoduleReviewChoice{
		"no choice for a submodule with drafts": nil,
		"another PR":                            routed("so/sr#4", 1, 1),
		"other counts":                          routed("so/sr#5", 2, 0),
		"expected to fold, now goes to a PR":    {{Path: "lib", Mode: "fold", Folded: 2}},
		"a submodule without drafts":            append(routed("so/sr#5", 1, 1), model.SubmoduleReviewChoice{Path: "lib", Mode: "fold", Folded: 1}),
	}
	for name, choices := range cases {
		got := map[string][]map[string]any{}
		app := subApp(t, recordReviews(t, got))
		app.pendingComments = subDrafts()

		_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "x", Submodules: choices})
		require.ErrorContains(t, err, "conflict:", name)
		assert.Empty(t, got, name)
		assert.Len(t, app.pendingComments, 2, name)
	}

	got := map[string][]map[string]any{}
	app := subApp(t, recordReviews(t, got))
	app.pendingComments = subDrafts()
	_, err := app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT", Body: "x", Submodules: routed("so/sr#5", 1, 1)})
	require.NoError(t, err)
	assert.Len(t, got["/repos/so/sr/pulls/5/reviews"], 1)
}

func TestAddDraftComment_ParentHeadMovedWithOnlySubmoduleDrafts_AddsBothKindsAndPinsOnlyParentDrafts(t *testing.T) {
	app := subApp(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	app.pendingComments, app.pendingHeadSHA = subDrafts()[:1], "sha"
	app.prCache.HeadSHA = "moved"

	got, err := app.AddDraftComment(subDrafts()[1])
	require.NoError(t, err)
	assert.Empty(t, got.HeadSHA, "submodule drafts pin no parent head")
	got, err = app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 1, Side: "RIGHT", Body: "parent"})
	require.NoError(t, err)
	assert.Equal(t, "moved", got.HeadSHA)

	app.prCache.HeadSHA = "moved again"
	_, err = app.AddDraftComment(model.DraftCommentDTO{Path: "a.go", Line: 2, Side: "RIGHT", Body: "parent"})
	require.ErrorContains(t, err, "older commit")
	_, err = app.AddDraftComment(subDrafts()[0])
	require.NoError(t, err, "a parent head move never blocks a submodule draft")
	assert.Equal(t, "moved", app.reviewCommitSHA())
}

func TestSubmoduleDrafts_SubmodulePRListsPointerFileOrBothAtOnePath_SendsOnlyDraftsOfAListedKind(t *testing.T) {
	ptr := &github.CommitFile{Filename: new("vendor"), Patch: new(twinPointerPatch)}
	file := &github.CommitFile{Filename: new("vendor"), Patch: new(twinFilePatch)}
	for name, tc := range map[string]struct {
		prFiles      []*github.CommitFile
		toPR, folded int
	}{
		"neither":      {nil, 0, 2},
		"file only":    {[]*github.CommitFile{file}, 1, 1},
		"pointer only": {[]*github.CommitFile{ptr}, 1, 1},
		"both":         {[]*github.CommitFile{ptr, file}, 2, 0},
	} {
		t.Run(name, func(t *testing.T) {
			app := twinApp(t, tc.prFiles)
			app.pendingComments = []model.DraftCommentDTO{
				{Submodule: "lib", Bump: "..new", Path: "lib/vendor", Pointer: true, Line: 1, Side: "RIGHT", Body: "pointer"},
				{Submodule: "lib", Bump: "..new", Path: "lib/vendor", Line: 3, Side: "RIGHT", Body: "file"},
			}

			drafts, err := app.SubmoduleDrafts(false)
			require.NoError(t, err)
			require.Len(t, drafts, 1)
			assert.Equal(t, []int{tc.toPR, tc.folded}, []int{drafts[0].ToPR, drafts[0].Folded})
		})
	}
}

func TestSubmoduleDrafts_FoldOnlySubmodulePRRetargetedToIncludeTheFile_RoutesDraftThere(t *testing.T) {
	var writes []string
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" "+r.URL.Path)
			_, _ = w.Write([]byte(`{"id":7}`))
			return
		}
		switch r.URL.Path {
		case "/repos/so/sr/pulls/5":
			_, _ = w.Write([]byte(`{"number":5,"state":"open","head":{"sha":"new"},"base":{"sha":"b2"}}`))
		case "/repos/so/sr/pulls/5/files":
			_, _ = w.Write([]byte(`[{"filename":"a.txt","patch":"` + strings.ReplaceAll(subPatch, "\n", `\n`) + `"},{"filename":"b.txt","patch":"@@ -1 +1 @@\n-x\n+y"}]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	app.prSubmodules["lib"].pr.Base = &github.PullRequestBranch{SHA: new("b1")}
	app.pendingComments = []model.DraftCommentDTO{{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "b"}}

	got, err := app.SubmoduleDrafts(false)

	require.NoError(t, err)
	assert.Equal(t, []model.SubmoduleDraftsDTO{{Path: "lib", PR: "so/sr#5", ToPR: 1, Rerouted: true}}, got)

	app.orphans = []orphanReview{{"so", "sr", 5, 10}}
	_, err = app.SubmitReview(shown(t, app, model.ReviewSubmitRequest{Verdict: "COMMENT", Submodules: []model.SubmoduleReviewChoice{{Path: "lib", Mode: "review", Verdict: "COMMENT"}}}))
	require.NoError(t, err)
	assert.Equal(t, []string{"DELETE /repos/so/sr/pulls/5/reviews/10", "POST /repos/so/sr/pulls/5/reviews"}, writes,
		"the orphan goes before the draft is posted to the retargeted PR")
}

func TestSubmoduleDrafts_FoldingPRCheckedRecently_SkipsTheRecheck(t *testing.T) {
	var gets atomic.Int32
	app := subAppRaw(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/so/sr/pulls/5" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		gets.Add(1)
		_, _ = w.Write([]byte(`{"number":5,"state":"open","head":{"sha":"new"}}`))
	})
	app.pendingComments = []model.DraftCommentDTO{{Submodule: "lib", Bump: "..new", Path: "lib/b.txt", Line: 1, Side: "RIGHT", Body: "b"}}
	app.prSubmodules["lib"].checkedAt = time.Now()

	_, err := app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Zero(t, gets.Load())

	app.prSubmodules["lib"].checkedAt = time.Now().Add(-2 * time.Minute)
	_, err = app.SubmoduleDrafts(false)
	require.NoError(t, err)
	assert.Equal(t, int32(1), gets.Load())
}
