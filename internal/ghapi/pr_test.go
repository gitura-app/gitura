package ghapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makePRJSON creates a minimal PR JSON response from the GitHub REST API.
func makePRJSON(number int, title, state, nodeID, htmlURL, headRef, baseRef, headSHA string, isDraft bool) map[string]any {
	return map[string]any{
		"id":       int64(number) * 100,
		"number":   number,
		"title":    title,
		"state":    state,
		"draft":    isDraft,
		"node_id":  nodeID,
		"html_url": htmlURL,
		"body":     "PR body",
		"labels":   []map[string]any{{"name": "bug", "color": "d73a4a", "description": "Something isn't working"}},
		"head": map[string]any{
			"ref": headRef,
			"sha": headSHA,
		},
		"base": map[string]any{
			"ref": baseRef,
		},
	}
}

// TestFetchPR_Success_MapsAllFields verifies that a successful API response is
// correctly mapped to PullRequestSummary, including IsDraft.
func TestFetchPR_Success_MapsAllFields(t *testing.T) {
	prJSON := makePRJSON(42, "My Feature", "open", "MDExOlB1bGxSZXF1ZXN0", "https://github.com/owner/repo/pull/42",
		"feature-branch", "main", "abc123sha", false)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/owner/repo/pulls/42", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.Marshal(prJSON)
		_, _ = fmt.Fprint(w, string(b))
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	summary, err := FetchPR(context.Background(), client, "owner", "repo", 42)
	require.NoError(t, err)
	require.NotNil(t, summary)

	assert.Equal(t, 42, summary.Number)
	assert.Equal(t, "My Feature", summary.Title)
	assert.Equal(t, "open", summary.State)
	assert.False(t, summary.IsDraft)
	assert.Equal(t, "feature-branch", summary.HeadBranch)
	assert.Equal(t, "main", summary.BaseBranch)
	assert.Equal(t, "abc123sha", summary.HeadSHA)
	assert.Equal(t, "https://github.com/owner/repo/pull/42", summary.HTMLURL)
	assert.Equal(t, "owner", summary.Owner)
	assert.Equal(t, "repo", summary.Repo)
	assert.Equal(t, []model.LabelDTO{{Name: "bug", Color: "d73a4a", Description: "Something isn't working"}}, summary.Labels)
}

// TestFetchPR_Draft_SetsDraftTrue verifies IsDraft is mapped correctly.
func TestFetchPR_Draft_SetsDraftTrue(t *testing.T) {
	prJSON := makePRJSON(1, "WIP", "open", "N1", "https://github.com/o/r/pull/1",
		"wip-branch", "main", "sha1", true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.Marshal(prJSON)
		_, _ = fmt.Fprint(w, string(b))
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	summary, err := FetchPR(context.Background(), client, "o", "r", 1)
	require.NoError(t, err)
	assert.True(t, summary.IsDraft)
}

func TestFetchPR_Dirty_SetsHasConflicts(t *testing.T) {
	prJSON := makePRJSON(1, "T", "open", "N1", "https://github.com/o/r/pull/1", "b", "main", "sha1", false)
	prJSON["mergeable_state"] = "dirty"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := json.Marshal(prJSON)
		_, _ = fmt.Fprint(w, string(b))
	}))
	defer srv.Close()

	summary, err := FetchPR(context.Background(), newTestClient(t, srv), "o", "r", 1)
	require.NoError(t, err)
	assert.True(t, summary.HasConflicts)
}

// TestFetchPR_NotFound_ReturnsNotFoundError verifies HTTP 404 produces a
// "notfound:" prefixed error.
func TestFetchPR_NotFound_ReturnsNotFoundError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"Not Found"}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	_, err := FetchPR(context.Background(), client, "owner", "repo", 99)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "notfound:")
}

// TestFetchPR_NetworkError_ReturnsGithubError verifies non-404 errors are
// prefixed with "github:".
func TestFetchPR_NetworkError_ReturnsGithubError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = fmt.Fprint(w, `{"message":"Internal Server Error"}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	_, err := FetchPR(context.Background(), client, "owner", "repo", 42)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "github:")
}

func TestFetchPR_Merged_ReportsMergedState(t *testing.T) {
	prJSON := makePRJSON(42, "t", "closed", "n", "u", "h", "main", "sha", false)
	prJSON["merged"] = true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(prJSON)
	}))
	defer srv.Close()

	summary, err := FetchPR(context.Background(), newTestClient(t, srv), "owner", "repo", 42)
	require.NoError(t, err)
	assert.Equal(t, "merged", summary.State)
}

func TestMergePR_LoadedPR_SendsMethodAndHeadSHA(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/repos/owner/repo/pulls/42/merge", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "squash", body["merge_method"])
		assert.Equal(t, "abc", body["sha"])
		_, _ = fmt.Fprint(w, `{"merged":true}`)
	}))
	defer srv.Close()

	require.NoError(t, MergePR(context.Background(), newTestClient(t, srv), "owner", "repo", 42, "abc", "squash"))
}

func TestMergePR_HeadMoved_ReturnsGithubError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = fmt.Fprint(w, `{"message":"Head branch was modified"}`)
	}))
	defer srv.Close()

	err := MergePR(context.Background(), newTestClient(t, srv), "owner", "repo", 42, "abc", "merge")
	require.ErrorContains(t, err, "github:")
}

func TestClosePR_LoadedPR_PatchesStateClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPatch, r.Method)
		assert.Equal(t, "/repos/owner/repo/pulls/42", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "closed", body["state"])
		_, _ = fmt.Fprint(w, `{}`)
	}))
	defer srv.Close()

	require.NoError(t, ClosePR(context.Background(), newTestClient(t, srv), "owner", "repo", 42))
}
