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

func TestSyncPendingReview_DraftsAtPointerRowAndFileReplacingIt_RestoresEachOnItsRow(t *testing.T) {
	thread := func(path string, line int, side, hunk string) map[string]any {
		th := map[string]any{"diffSide": side, "subjectType": "LINE", "originalLine": line, "comments": map[string]any{"nodes": []map[string]any{
			{"pullRequestReview": map[string]any{"databaseId": 9}, "path": path, "body": hunk, "diffHunk": hunk},
		}}}
		if line == 0 {
			th["subjectType"], th["originalLine"] = "FILE", nil
		}
		return th
	}
	threads := []map[string]any{
		thread("vendor", 3, "RIGHT", "@@ -0,0 +1,3 @@\n+x\n+y\n+z"),
		thread("vendor", 1, "LEFT", "@@ -1 +1 @@\n-Subproject commit a"),
		thread("vendor", 1, "RIGHT", "@@ -1 +1 @@\n-Subproject commit a\n+Subproject commit b"),
		thread("vendor", 1, "RIGHT", "@@ -0,0 +1,3 @@\n+x"),
		thread("vendor", 0, "RIGHT", "file-level"),
		thread("solo", 1, "RIGHT", "@@ -1 +1 @@\n-Subproject commit c\n+Subproject commit d"),
	}
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
			"reviewThreads": map[string]any{"nodes": threads, "pageInfo": map[string]any{"hasNextPage": false}},
		}}}}))
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":9,"state":"PENDING","commit_id":"sha"}]`))
	}))
	defer srv.Close()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	app := signIn(&Session{
		ctx: context.Background(), prOwner: "o", prRepo: "r", prNumber: 1,
		prCache: &model.PullRequestSummary{HeadSHA: "sha"},
		prFilesCache: []*github.CommitFile{
			{Filename: new("vendor"), Status: new("modified"), Patch: new("@@ -1 +1 @@\n-Subproject commit a\n+Subproject commit b")},
			{Filename: new("vendor"), Status: new("added"), Patch: new("@@ -0,0 +1,3 @@\n+x\n+y\n+z")},
			{Filename: new("solo"), Status: new("modified"), Patch: new("@@ -1 +1 @@\n-Subproject commit c\n+Subproject commit d")},
		},
		prSubmodules:  map[string]*prSubmodule{"vendor": {path: "vendor"}, "solo": {path: "solo"}},
		prSubmoduleOf: map[*github.CommitFile]*prSubmodule{},
	}, client, "")

	state, err := app.SyncPendingReview()
	require.NoError(t, err)
	var pointer []bool
	for _, d := range state.Comments {
		pointer = append(pointer, d.Pointer)
		assert.Empty(t, d.Submodule, d.Body)
	}
	assert.Equal(t, []bool{false, true, true, false, false, true}, pointer,
		"only the file's hunk holds RIGHT 3; only the pointer's LEFT 1; RIGHT 1 by its line; a file-level draft goes to the file; a lone row is itself")
}
