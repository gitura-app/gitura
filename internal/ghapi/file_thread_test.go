package ghapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestAddFileReviewThread_Success_SendsFileSubjectForReview(t *testing.T) {
	var got struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		_, _ = w.Write([]byte(`{"data":{"addPullRequestReviewThread":{"thread":{"id":"PRRT_1"}}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	require.NoError(t, AddFileReviewThread(context.Background(), srv.Client(), "PRR_1", "a.go", "split this"))
	assert.Contains(t, got.Query, "subjectType: FILE")
	assert.Equal(t, map[string]any{"reviewID": "PRR_1", "path": "a.go", "body": "split this"}, got.Variables)
}

func TestFetchPendingReviewDrafts_MixedThreads_ReturnsOwnLineRangeAndFileDrafts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{
			"pageInfo":{"hasNextPage":false},
			"nodes":[
				{"diffSide":"RIGHT","originalLine":9,"originalStartLine":7,"startDiffSide":"RIGHT","subjectType":"LINE",
				 "comments":{"nodes":[{"body":"range","path":"a.go","pullRequestReview":{"databaseId":7}}]}},
				{"diffSide":"RIGHT","originalLine":1,"subjectType":"FILE",
				 "comments":{"nodes":[{"body":"file","path":"a.go","pullRequestReview":{"databaseId":7}}]}},
				{"diffSide":"LEFT","originalLine":3,"subjectType":"LINE",
				 "comments":{"nodes":[{"body":"someone else","path":"b.go","pullRequestReview":{"databaseId":8}}]}}
			]}}}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	drafts, err := FetchPendingReviewDrafts(context.Background(), srv.Client(), "o", "r", 1, 7)
	require.NoError(t, err)
	assert.Equal(t, []model.DraftCommentDTO{
		{Path: "a.go", Body: "range", Side: "RIGHT", Line: 9, StartLine: 7, StartSide: "RIGHT"},
		{Path: "a.go", Body: "file", Side: "RIGHT"},
	}, drafts)
}

func TestFetchPendingReviewDrafts_ReviewRepliesToThread_ReturnsReplyDrafts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{
			"pageInfo":{"hasNextPage":false},
			"nodes":[
				{"diffSide":"RIGHT","originalLine":9,"subjectType":"LINE",
				 "comments":{"nodes":[{"body":"own","path":"a.go","pullRequestReview":{"databaseId":7}}]}},
				{"id":"PRRT_2","diffSide":"RIGHT","originalLine":3,"subjectType":"LINE",
				 "comments":{"nodes":[{"body":"theirs","path":"b.go","pullRequestReview":{"databaseId":8}},
				  {"body":"first","pullRequestReview":{"databaseId":7}},{"body":"other","pullRequestReview":{"databaseId":8}},
				  {"body":"second","pullRequestReview":{"databaseId":7}}]}}
			]}}}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	drafts, err := FetchPendingReviewDrafts(context.Background(), srv.Client(), "o", "r", 1, 7)
	require.NoError(t, err)
	assert.Equal(t, []model.DraftCommentDTO{
		{Path: "a.go", Body: "own", Side: "RIGHT", Line: 9},
		{Path: "b.go", Body: "first", Side: "RIGHT", ThreadID: "PRRT_2"},
		{Path: "b.go", Body: "second", Side: "RIGHT", ThreadID: "PRRT_2"},
	}, drafts)
}

func TestFetchPendingReviewDrafts_ReviewRepliesToThreadItStarts_ReturnsUnheldCommentsWithTheThread(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{
			"pageInfo":{"hasNextPage":false},
			"nodes":[
				{"diffSide":"RIGHT","originalLine":3,"subjectType":"LINE",
				 "comments":{"nodes":[{"body":"own","path":"a.go","pullRequestReview":{"databaseId":7}},{"body":"more","pullRequestReview":{"databaseId":7}}]}}
			]}}}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	drafts, err := FetchPendingReviewDrafts(context.Background(), srv.Client(), "o", "r", 1, 7)
	require.ErrorIs(t, err, ErrUnheldComments)
	assert.Equal(t, []model.DraftCommentDTO{{Path: "a.go", Body: "own", Line: 3, Side: "RIGHT"}}, drafts)
}

func TestFetchPendingReviewDrafts_ThreadCommentsHaveMorePages_ReadsThemAll(t *testing.T) {
	var cursors []any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Query, "reviewThreads") {
			_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{
				"pageInfo":{"hasNextPage":false},
				"nodes":[
					{"id":"T1","diffSide":"RIGHT","originalLine":9,"subjectType":"LINE",
					 "comments":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},
					  "nodes":[{"body":"bot says","path":"a.go","pullRequestReview":{"databaseId":3}}]}}
				]}}}}}`))
			return
		}
		assert.Equal(t, "T1", req.Variables["id"])
		cursors = append(cursors, req.Variables["after"])
		if req.Variables["after"] == "c1" {
			_, _ = w.Write([]byte(`{"data":{"node":{"comments":{"pageInfo":{"hasNextPage":true,"endCursor":"c2"},
				"nodes":[{"id":"C2","body":"other","pullRequestReview":{"databaseId":3}}]}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"node":{"comments":{"pageInfo":{"hasNextPage":false},
			"nodes":[{"id":"C3","body":"own reply","pullRequestReview":{"databaseId":7}}]}}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	drafts, err := FetchPendingReviewDrafts(context.Background(), srv.Client(), "o", "r", 1, 7)
	require.NoError(t, err)
	assert.Equal(t, []any{"c1", "c2"}, cursors)
	assert.Equal(t, []model.DraftCommentDTO{{Path: "a.go", Body: "own reply", Side: "RIGHT", ThreadID: "T1", RemoteID: "C3"}}, drafts)
}

func TestMapGraphQLThread_FileSubject_HasNoLine(t *testing.T) {
	one := 1
	dto := mapGraphQLThread(graphQLThread{
		SubjectType: "FILE",
		Comments:    graphQLCommentConnection{Nodes: []graphQLComment{{Path: "a.go", OriginalLine: &one}}},
	})
	assert.Zero(t, dto.Line)
	assert.False(t, dto.Outdated)
}

func TestAddReviewThread_LineRangeAndFile_SendSubjectAndPositionAndReturnCommentID(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		got = append(got, req.Variables)
		_, _ = w.Write([]byte(`{"data":{"addPullRequestReviewThread":{"thread":{"comments":{"nodes":[{"id":"C_1","body":"stored"}]}}}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	c, err := AddReviewThread(context.Background(), srv.Client(), "PRR_1",
		model.DraftCommentDTO{Path: "a.go", Body: "range", Line: 9, Side: "RIGHT", StartLine: 7, StartSide: "RIGHT"})
	require.NoError(t, err)
	assert.Equal(t, ReviewComment{ID: "C_1", Body: "stored"}, c)
	_, err = AddReviewThread(context.Background(), srv.Client(), "PRR_1", model.DraftCommentDTO{Path: "a.go", Body: "file", Side: "RIGHT"})
	require.NoError(t, err)

	assert.Equal(t, []map[string]any{
		{"reviewID": "PRR_1", "path": "a.go", "body": "range", "subject": "LINE", "line": float64(9), "side": "RIGHT", "startLine": float64(7), "startSide": "RIGHT"},
		{"reviewID": "PRR_1", "path": "a.go", "body": "file", "subject": "FILE"},
	}, got)
}

func TestAddReviewThread_AnswerWithoutThread_ReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"addPullRequestReviewThread":{"thread":null}}}`))
	}))
	defer srv.Close()
	origURL := githubGraphQLURL
	githubGraphQLURL = srv.URL
	defer func() { githubGraphQLURL = origURL }()

	_, err := AddReviewThread(context.Background(), srv.Client(), "PRR_1", model.DraftCommentDTO{Path: "a.go", Body: "x"})
	require.ErrorContains(t, err, "github:")
}
