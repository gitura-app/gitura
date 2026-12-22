package review

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

// A thread reload that lands while a reply is in flight must not redirect or break the cache write.
func TestReplyToComment_ThreadsReloadedDuringRequest_KeepsReply(t *testing.T) {
	app := &Session{
		ctx:      context.Background(),
		prOwner:  "o",
		prRepo:   "r",
		prNumber: 1,
		prCache:  &model.PullRequestSummary{},
		threads: []model.CommentThreadDTO{
			{RootID: 5},
			{RootID: 10},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.threads = []model.CommentThreadDTO{{RootID: 10}} // reload dropped thread 5
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id": 99, "body": "reply", "pull_request_review_id": 7}`))
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	signIn(app, client, "")

	dto, err := app.ReplyToComment(10, "reply")
	require.NoError(t, err)
	assert.Equal(t, int64(7), dto.ReviewID)
	require.Len(t, app.threads, 1)
	assert.Len(t, app.threads[0].Comments, 1)
}

func TestDeleteComment_OnlyReviewComment_DropsCommentAndThread(t *testing.T) {
	app := &Session{
		ctx:      context.Background(),
		prOwner:  "o",
		prRepo:   "r",
		prNumber: 1,
		prCache:  &model.PullRequestSummary{},
		threads: []model.CommentThreadDTO{
			{RootID: 5, Comments: []model.ReviewCommentDTO{{ID: 5}}},
			{RootID: 10, Comments: []model.ReviewCommentDTO{{ID: 10}, {ID: 11}}},
		},
	}
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deleted = append(deleted, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	signIn(app, client, "")

	require.NoError(t, app.DeleteComment("review_comment", 5))
	require.NoError(t, app.DeleteComment("review_comment", 11))

	assert.Equal(t, []string{"DELETE /repos/o/r/pulls/comments/5", "DELETE /repos/o/r/pulls/comments/11"}, deleted)
	require.Len(t, app.threads, 1)
	assert.Equal(t, []model.ReviewCommentDTO{{ID: 10}}, app.threads[0].Comments)
	assert.ErrorContains(t, app.DeleteComment("review", 1), "validation:")
}
