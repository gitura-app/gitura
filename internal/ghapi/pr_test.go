package ghapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"

	"app/internal/model"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makePRJSON creates a minimal PR JSON response from the GitHub REST API.
func makePRJSON(number int, title, state, nodeID, htmlURL, headRef, headSHA string, isDraft bool) map[string]any {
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
			"ref": "main",
		},
	}
}

// TestFetchPR_Success_MapsAllFields verifies that a successful API response is
// correctly mapped to PullRequestSummary, including IsDraft.
func TestFetchPR_Success_MapsAllFields(t *testing.T) {
	prJSON := makePRJSON(42, "My Feature", "open", "MDExOlB1bGxSZXF1ZXN0", "https://github.com/owner/repo/pull/42",
		"feature-branch", "abc123sha", false)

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
		"wip-branch", "sha1", true)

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
	prJSON := makePRJSON(1, "T", "open", "N1", "https://github.com/o/r/pull/1", "b", "sha1", false)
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
	prJSON := makePRJSON(42, "t", "closed", "n", "u", "h", "sha", false)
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

func TestFetchPR_InStack_ReturnsItsPlaceInTheStack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"number":42,"base":{"ref":"feat1"},"stack":{"base":{"ref":"main"},"number":7,"position":2,"size":3}}`)
	}))
	defer srv.Close()

	summary, err := FetchPR(t.Context(), newTestClient(t, srv), "owner", "repo", 42)
	require.NoError(t, err)
	assert.Equal(t, "main", summary.StackBase)
	assert.Equal(t, []int{7, 2, 3}, []int{summary.StackNumber, summary.StackPosition, summary.StackSize})
}

func TestFetchStack_MixedStates_ReturnsAllBottomFirst(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/stacks/7" {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprint(w, `{"number":7,"pull_requests":[
			{"number":40,"title":"Merged","state":"closed","merged_at":"2026-12-29T15:50:07Z"},
			{"number":41,"title":"Closed","state":"closed"},
			{"number":42,"title":"Draft","state":"open","draft":true,"head":{"sha":"abc"},"html_url":"https://github.com/owner/repo/pull/42"}]}`)
	}))
	defer srv.Close()
	client := newTestClient(t, srv)

	prs, err := FetchStack(t.Context(), client, "owner", "repo", 7)
	require.NoError(t, err)
	assert.Equal(t, []model.StackedPR{
		{Number: 40, Title: "Merged", State: "merged"},
		{Number: 41, Title: "Closed", State: "closed"},
		{Number: 42, Title: "Draft", State: "open", HeadSHA: "abc", IsDraft: true, HTMLURL: "https://github.com/owner/repo/pull/42"},
	}, prs)

	_, err = FetchStack(t.Context(), client, "owner", "repo", 8)
	require.ErrorContains(t, err, "notfound:")
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMergeStackedPR_Accepted_WaitsForTheOutcome(t *testing.T) {
	const pending = `{"status":"pending","details":{"message":"Merging","uuid":"u1"}}`
	for name, tc := range map[string]struct {
		accept, outcome, wantErr string
	}{
		"merged":         {pending, `{"status":"merged","details":{"message":"Merged","sha":"def"}}`, ""},
		"rule failure":   {pending, `{"status":"failed","details":{"message":"Review required"}}`, "github: merge stacked PR owner/repo#42: Review required"},
		"never ends":     {pending, pending, "still merging"},
		"already queued": {`{"status":"enqueued","details":{"message":"Already in the merge queue"}}`, "", "Already in the merge queue"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				polls := 0
				answer := func(r *http.Request) (*http.Response, error) {
					status, body := http.StatusAccepted, tc.accept
					if r.Method == http.MethodPut {
						assert.Equal(t, "/repos/owner/repo/pulls/42/merge-async", r.URL.Path)
						sent, err := io.ReadAll(r.Body)
						require.NoError(t, err)
						assert.JSONEq(t, `{"sha":"abc","merge_method":"squash","merge_action":"direct_merge"}`, string(sent))
					} else {
						assert.Equal(t, "/repos/owner/repo/pulls/42/merge-async/u1", r.URL.Path)
						status, body = http.StatusOK, pending
						if polls++; polls > 1 {
							body = tc.outcome
						}
					}
					return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
				}
				client, err := github.NewClient(github.WithHTTPClient(&http.Client{Transport: roundTripper(answer)}))
				require.NoError(t, err)

				err = MergeStackedPR(t.Context(), client, "owner", "repo", 42, "abc", "squash")
				if tc.wantErr == "" {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, tc.wantErr)
				}
			})
		})
	}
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
