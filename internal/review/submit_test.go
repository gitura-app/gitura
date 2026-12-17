package review

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestSubmitReview_WithFileComment_CreatesPendingReviewWithLineCommentsOnly(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		if r.Method == http.MethodPost {
			if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&got)) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	app := signIn(&Session{ctx: context.Background(), prCache: &model.PullRequestSummary{HeadSHA: "sha"}, prFilesCache: []*github.CommitFile{}}, client, "")
	app.pendingComments = []model.DraftCommentDTO{
		{Path: "a.go", Line: 3, Side: "RIGHT", Body: "line"},
		{Path: "a.go", Side: "RIGHT", Body: "file"},
	}

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "APPROVE", Body: "lgtm"})
	require.Error(t, err)
	assert.NotContains(t, got, "event", "the review must stay pending until file comments join it")
	assert.Len(t, got["comments"], 1)
	assert.Len(t, app.pendingComments, 2, "a failed submit keeps the drafts")
}

func TestSubmitReview_PendingCreateAnswers5xx_RetryDeletesOnlyTheReviewItLeft(t *testing.T) {
	for name, tc := range map[string]struct {
		before                 bool
		remotePath, remoteBody string
		remoteLine             int
		deleted                []string
	}{
		"left by the failed request":                       {false, "a.go", "line", 3, []string{"/repos/o/r/pulls/1/reviews/9"}},
		"started on github.com":                            {false, "a.go", "mine on the web", 3, nil},
		"started on github.com, same text on another file": {false, "b.go", "line", 3, nil},
		"started on github.com, same text on another line": {false, "a.go", "line", 4, nil},
		"there before, matching the drafts":                {true, "a.go", "line", 3, nil},
	} {
		t.Run(name, func(t *testing.T) {
			fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(w, `{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[
					{"diffSide":"RIGHT","originalLine":%d,"subjectType":"LINE",
					 "comments":{"nodes":[{"body":%q,"path":%q,"pullRequestReview":{"databaseId":9}}]}}]}}}}}`, tc.remoteLine, tc.remoteBody, tc.remotePath)
			})
			var deleted []string
			created := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && !created:
					created = true
					w.WriteHeader(http.StatusBadGateway)
				case r.Method == http.MethodGet && r.URL.Query().Get("page") == "":
					w.Header().Set("Link", `<http://`+r.Host+r.URL.Path+`?page=2>; rel="next"`)
					_, _ = w.Write([]byte(`[{"id":1,"state":"COMMENTED"}]`))
				case r.Method == http.MethodGet && (created || tc.before):
					_, _ = w.Write([]byte(`[{"id":9,"state":"PENDING","commit_id":"sha"}]`))
				case r.Method == http.MethodGet:
					_, _ = w.Write([]byte(`[]`))
				case r.Method == http.MethodDelete:
					deleted = append(deleted, r.URL.Path)
					_, _ = w.Write([]byte(`{}`))
				default:
					w.WriteHeader(http.StatusUnprocessableEntity)
				}
			}))
			defer srv.Close()
			base := srv.URL + "/"
			client, err := github.NewClient(github.WithURLs(&base, nil))
			require.NoError(t, err)
			app := signIn(&Session{ctx: context.Background(), prCache: &model.PullRequestSummary{HeadSHA: "sha"}, prFilesCache: []*github.CommitFile{}, prOwner: "o", prRepo: "r", prNumber: 1}, client, "")
			app.pendingComments = []model.DraftCommentDTO{
				{Path: "a.go", Line: 3, Side: "RIGHT", Body: "line"},
				{Path: "a.go", Side: "RIGHT", Body: "file"},
			}

			_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
			require.Error(t, err)
			_, _ = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
			assert.Equal(t, tc.deleted, deleted)
		})
	}
}

func TestSubmitReview_DeletingPendingReviewFails_KeepsItForRetry(t *testing.T) {
	var posted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posted = posted || r.Method == http.MethodPost
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	app := signIn(&Session{ctx: context.Background(), prCache: &model.PullRequestSummary{HeadSHA: "sha"}, prFilesCache: []*github.CommitFile{}, pendingReviewID: 5}, client, "")
	app.pendingComments = []model.DraftCommentDTO{{Path: "a.go", Side: "RIGHT", Body: "file"}}

	_, err = app.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
	require.ErrorContains(t, err, "github: delete pending review")
	assert.Equal(t, int64(5), app.pendingReviewID)
	assert.False(t, posted, "no new review while the old pending one may still exist")
}
