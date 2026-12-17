package review

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestPostImmediateComment_WholeFile_SendsFileSubjectWithoutLine(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&got)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id": 1}`))
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	app := signIn(&Session{ctx: context.Background(), prCache: &model.PullRequestSummary{HeadSHA: "sha"}, prFilesCache: []*github.CommitFile{}}, client, "")

	_, err = app.PostImmediateComment(model.DraftCommentDTO{Path: "a.go", Side: "RIGHT", Body: "x"})
	require.NoError(t, err)
	assert.Equal(t, "file", got["subject_type"])
	assert.NotContains(t, got, "line")
	assert.NotContains(t, got, "side")
}
