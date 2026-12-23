package ghapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

type prStatusRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

// fakeGraphQL points the package at a server that answers with what handle returns, and records the requests.
func fakeGraphQL(t *testing.T, handle func(w http.ResponseWriter, req prStatusRequest) string) (*http.Client, *[]prStatusRequest) {
	t.Helper()
	var requests []prStatusRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req prStatusRequest
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		requests = append(requests, req)
		_, err := w.Write([]byte(handle(w, req)))
		assert.NoError(t, err)
	}))
	orig := githubGraphQLURL
	githubGraphQLURL = srv.URL
	t.Cleanup(func() {
		githubGraphQLURL = orig
		srv.Close()
	})
	return srv.Client(), &requests
}

// answerPRs answers a status request with one pull request per alias, titled after its number.
func answerPRs(req prStatusRequest) string {
	var aliases []string
	for name, v := range req.Variables {
		if i, ok := strings.CutPrefix(name, "number"); ok {
			aliases = append(aliases, fmt.Sprintf(`"a%s":{"pullRequest":{"title":"PR %v","state":"OPEN"}}`, i, v))
		}
	}
	return `{"data":{` + strings.Join(aliases, ",") + `}}`
}

func prIDs(n int) []model.PRID {
	ids := make([]model.PRID, n)
	for i := range ids {
		ids[i] = model.PRID{Owner: "o", Repo: "r", Number: i + 1}
	}
	return ids
}

func fetchOne(t *testing.T, pullRequest string) *model.PRStatus {
	t.Helper()
	client, _ := fakeGraphQL(t, func(http.ResponseWriter, prStatusRequest) string {
		return `{"data":{"a0":{"pullRequest":` + pullRequest + `}}}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(1))
	require.NoError(t, err)
	require.NotNil(t, got[0])
	return got[0]
}

func threadNodes(n int, resolved bool) string {
	return strings.TrimSuffix(strings.Repeat(fmt.Sprintf(`{"isResolved":%t},`, resolved), n), ",")
}

func TestFetchPRStatuses_ManyIDs_BatchesAndKeepsOrder(t *testing.T) {
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string { return answerPRs(req) })
	ids := prIDs(2*prsPerQuery + 1)

	got, err := FetchPRStatuses(context.Background(), client, ids)

	require.NoError(t, err)
	require.Len(t, *requests, 3)
	for i, want := range []int{prsPerQuery, prsPerQuery, 1} {
		assert.Len(t, (*requests)[i].Variables, 3*want)
	}
	require.Len(t, got, len(ids))
	for i, s := range got {
		require.NotNil(t, s)
		assert.Equal(t, ids[i], s.PRID)
		assert.Equal(t, fmt.Sprintf("PR %d", i+1), s.Title)
	}
}

func TestFetchPRStatuses_NoIDs_SendsNothing(t *testing.T) {
	client, requests := fakeGraphQL(t, func(http.ResponseWriter, prStatusRequest) string { return `{}` })
	got, err := FetchPRStatuses(context.Background(), client, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Empty(t, *requests)
}

func TestFetchPRStatuses_HostileNames_StayInVariables(t *testing.T) {
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string { return answerPRs(req) })
	_, err := FetchPRStatuses(context.Background(), client, []model.PRID{{Owner: `x") { evil }`, Repo: "%d", Number: 1}})
	require.NoError(t, err)
	assert.NotContains(t, (*requests)[0].Query, "evil")
	assert.Equal(t, `x") { evil }`, (*requests)[0].Variables["owner0"])
	assert.Equal(t, "%d", (*requests)[0].Variables["repo0"])
}

func TestFetchPRStatuses_FullPullRequest_MapsEveryField(t *testing.T) {
	got := fetchOne(t, `{"id":"PR_1","title":"T","state":"MERGED","isDraft":true,"url":"https://github.com/o/r/pull/1",
		"updatedAt":"2026-01-02T03:04:05Z","author":{"login":"ann"},"headRefName":"feat","headRefOid":"abc","baseRefName":"main",
		"mergeable":"CONFLICTING","reviewDecision":"CHANGES_REQUESTED","comments":{"totalCount":4},"reviews":{"totalCount":5},
		"reviewThreads":{"totalCount":3,"nodes":[{"isResolved":true},{"isResolved":false},{"isResolved":false}]},"statusCheckRollup":null}`)
	assert.Equal(t, &model.PRStatus{
		PRID: model.PRID{Owner: "o", Repo: "r", Number: 1}, Title: "T", State: "merged", IsDraft: true,
		HTMLURL: "https://github.com/o/r/pull/1", AuthorLogin: "ann", HeadBranch: "feat", HeadSHA: "abc", BaseBranch: "main",
		HasConflicts: true, Mergeable: "conflicting", ReviewDecision: "changes_requested",
		ThreadCount: 3, UnresolvedCount: 2, CommentCount: 4, ReviewCount: 5,
		Checks: model.PRChecks{State: "none", Failures: []model.PRCheck{}}, UpdatedAt: "2026-01-02T03:04:05Z",
	}, got)

	body, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(body), `{"owner":"o","repo":"r","number":1,"title":"T"`)
}

func TestFetchPRStatuses_DeletedAuthor_LeavesLoginEmpty(t *testing.T) {
	got := fetchOne(t, `{"state":"OPEN","author":null,"reviewDecision":null,"mergeable":"UNKNOWN"}`)
	assert.Empty(t, got.AuthorLogin)
	assert.Empty(t, got.ReviewDecision)
	assert.Equal(t, "unknown", got.Mergeable)
	assert.False(t, got.HasConflicts)
}

func TestFetchPRStatuses_UnseenPullRequests_AreNilWithoutError(t *testing.T) {
	client, _ := fakeGraphQL(t, func(http.ResponseWriter, prStatusRequest) string {
		return `{"data":{"a0":null,"a1":{"pullRequest":{"title":"seen"}},"a2":{"pullRequest":null},"a3":null},"errors":[
			{"type":"NOT_FOUND","path":["a0"],"message":"Could not resolve to a Repository"},
			{"type":"NOT_FOUND","path":["a2","pullRequest"],"message":"Could not resolve to a PullRequest"},
			{"type":"FORBIDDEN","path":["a3"],"message":"Resource protected by organization SAML enforcement"}]}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(4))
	require.NoError(t, err)
	require.Len(t, got, 4)
	assert.Nil(t, got[0])
	require.NotNil(t, got[1])
	assert.Equal(t, "seen", got[1].Title)
	assert.Equal(t, 2, got[1].Number)
	assert.Nil(t, got[2])
	assert.Nil(t, got[3])
}

func TestFetchPRStatuses_ForbiddenChecks_DegradeToNone(t *testing.T) {
	client, _ := fakeGraphQL(t, func(http.ResponseWriter, prStatusRequest) string {
		return `{"data":{"a0":{"pullRequest":{"title":"T","statusCheckRollup":null}}},"errors":[
			{"type":"FORBIDDEN","path":["a0","pullRequest","statusCheckRollup"],"message":"Resource not accessible by integration"}]}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(1))
	require.NoError(t, err)
	assert.Equal(t, "T", got[0].Title)
	assert.Equal(t, model.PRChecks{State: "none", Failures: []model.PRCheck{}}, got[0].Checks)
}

func TestFetchPRStatuses_OtherGraphQLError_ReturnsItAndReadsOn(t *testing.T) {
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
		if _, first := req.Variables["owner0"]; first {
			return `{"data":{"a0":{"pullRequest":{"title":"PR 1"}},"a1":null},"errors":[{"path":["a1"],"message":"Something went wrong"},{"type":"NOT_FOUND","message":"gone"}]}`
		}
		return answerPRs(req)
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(prsPerQuery+1))
	assert.ErrorContains(t, err, "Something went wrong")
	assert.NotContains(t, err.Error(), "gone")
	assert.Len(t, *requests, 2)
	assert.NotNil(t, got[0])
	assert.Nil(t, got[1])
	assert.NotNil(t, got[prsPerQuery])
}

func TestFetchPRStatuses_NoUsableData_ReturnsError(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"empty answer":            {`{}`, "no data"},
		"null data":               {`{"data":null}`, "no data"},
		"not JSON":                {`<html>`, "decode GraphQL response"},
		"unexpected shape":        {`{"data":[]}`, "decode GraphQL data"},
		"forbidden with no data":  {`{"data":null,"errors":[{"type":"FORBIDDEN","message":"no access"}]}`, "no access"},
		"rejected query, no data": {`{"errors":[{"message":"Field 'x' doesn't exist"}]}`, "doesn't exist"},
	} {
		t.Run(name, func(t *testing.T) {
			client, requests := fakeGraphQL(t, func(http.ResponseWriter, prStatusRequest) string { return tc.body })
			got, err := FetchPRStatuses(context.Background(), client, prIDs(prsPerQuery+1))
			assert.ErrorContains(t, err, tc.want)
			assert.Len(t, got, prsPerQuery+1)
			assert.Len(t, *requests, 1)
		})
	}
}

func TestFetchPRStatuses_Unauthorized_StopsWithAuthError(t *testing.T) {
	client, requests := fakeGraphQL(t, func(w http.ResponseWriter, _ prStatusRequest) string {
		w.WriteHeader(http.StatusUnauthorized)
		return `{}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(prsPerQuery+1))
	assert.ErrorContains(t, err, "auth:")
	assert.Len(t, got, prsPerQuery+1)
	assert.Len(t, *requests, 1)
}

func TestFetchPRStatuses_RateLimited_ReturnsWhatWasRead(t *testing.T) {
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	for name, status := range map[string]int{"as HTTP 403": http.StatusForbidden, "in the body": http.StatusOK} {
		t.Run(name, func(t *testing.T) {
			client, requests := fakeGraphQL(t, func(w http.ResponseWriter, req prStatusRequest) string {
				if _, first := req.Variables["owner0"]; first {
					return answerPRs(req)
				}
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
				w.WriteHeader(status)
				return `{"message":"API rate limit exceeded","errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`
			})
			got, err := FetchPRStatuses(context.Background(), client, prIDs(3*prsPerQuery))
			var limited *github.RateLimitError
			require.ErrorAs(t, err, &limited)
			assert.True(t, limited.Rate.Reset.Equal(github.Timestamp{Time: reset}))
			assert.Len(t, *requests, 2)
			assert.NotNil(t, got[prsPerQuery-1])
			assert.Nil(t, got[prsPerQuery])
		})
	}
}

func TestFetchPRStatuses_ManyThreads_PagesThatPullRequest(t *testing.T) {
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
		if req.Variables["id"] == nil {
			return `{"data":{"a0":{"pullRequest":{"id":"PR_1","reviewThreads":{"totalCount":103,"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[` + threadNodes(100, true) + `]}}},
				"a1":{"pullRequest":{"id":"PR_2","reviewThreads":{"totalCount":1,"nodes":[{"isResolved":false}]}}}}}`
		}
		return `{"data":{"node":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[` + threadNodes(3, false) + `]}}}}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(2))
	require.NoError(t, err)
	require.Len(t, *requests, 2)
	assert.Equal(t, map[string]any{"id": "PR_1", "threads": "c1", "moreThreads": true, "moreChecks": false}, (*requests)[1].Variables)
	assert.Equal(t, 103, got[0].ThreadCount)
	assert.Equal(t, 3, got[0].UnresolvedCount)
	assert.False(t, got[0].UnresolvedCapped)
	assert.Equal(t, 1, got[1].UnresolvedCount)
}

func TestFetchPRStatuses_EndlessThreads_CapsUnresolvedCount(t *testing.T) {
	page := `"reviewThreads":{"totalCount":5000,"pageInfo":{"hasNextPage":true,"endCursor":"c"},"nodes":[` + threadNodes(100, false) + `]}`
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
		if req.Variables["id"] == nil {
			return `{"data":{"a0":{"pullRequest":{"id":"PR_1",` + page + `}}}}`
		}
		return `{"data":{"node":{` + page + `}}}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(1))
	require.NoError(t, err)
	assert.Len(t, *requests, maxPRPages)
	assert.Equal(t, 5000, got[0].ThreadCount)
	assert.Equal(t, 100*maxPRPages, got[0].UnresolvedCount)
	assert.True(t, got[0].UnresolvedCapped)
}

func TestFetchPRStatuses_RateLimitedWhilePaging_KeepsFirstPages(t *testing.T) {
	first := `{"pullRequest":{"id":"PR","reviewThreads":{"totalCount":200,"pageInfo":{"hasNextPage":true,"endCursor":"c"},"nodes":[{"isResolved":false}]}}}`
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
		if req.Variables["id"] == nil {
			return `{"data":{"a0":` + first + `,"a1":` + first + `}}`
		}
		return `{"errors":[{"type":"RATE_LIMITED","message":"slow down"}]}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(2))
	assert.True(t, isRateLimit(err))
	assert.Len(t, *requests, 2)
	for _, s := range got {
		require.NotNil(t, s)
		assert.Equal(t, 1, s.UnresolvedCount)
		assert.True(t, s.UnresolvedCapped)
	}
}

func TestFetchPRStatuses_MixedChecks_RollsUpBothKinds(t *testing.T) {
	got := fetchOne(t, `{"statusCheckRollup":{"contexts":{
		"checkRunCountsByState":[{"state":"SUCCESS","count":3},{"state":"SKIPPED","count":2},{"state":"NEUTRAL","count":1},
			{"state":"TIMED_OUT","count":1},{"state":"IN_PROGRESS","count":1},{"state":"FAILURE","count":0}],
		"statusContextCountsByState":[{"state":"SUCCESS","count":1},{"state":"ERROR","count":1},{"state":"EXPECTED","count":1}],
		"nodes":[{"name":"build","conclusion":"SUCCESS"},{"name":"lint","conclusion":"NEUTRAL"},{"name":"e2e","conclusion":"TIMED_OUT","detailsUrl":"https://ci/e2e"},
			{"name":"slow","status":"IN_PROGRESS","conclusion":null},null,{"context":"deploy","state":"ERROR","targetUrl":"https://ci/deploy"},{"context":"docs","state":"SUCCESS"}]}}}`)
	e2e := model.PRCheck{Name: "e2e", Result: "failed", State: "timed_out", URL: "https://ci/e2e"}
	deploy := model.PRCheck{Name: "deploy", Result: "failed", State: "error", URL: "https://ci/deploy"}
	assert.Equal(t, model.PRChecks{
		State: "failure", Total: 11, Passed: 4, Failed: 2, Pending: 2, Skipped: 3,
		Failures: []model.PRCheck{e2e, deploy},
		Runs: []model.PRCheck{
			{Name: "build", Result: "passed", State: "success"}, {Name: "lint", Result: "skipped", State: "neutral"}, e2e,
			{Name: "slow", Result: "pending", State: "in_progress"}, deploy, {Name: "docs", Result: "passed", State: "success"},
		},
	}, got.Checks)
}

func TestFetchPRStatuses_CheckURLs_KeepOnlyWebLinks(t *testing.T) {
	got := fetchOne(t, `{"statusCheckRollup":{"contexts":{"nodes":[
		{"name":"run","conclusion":"FAILURE","detailsUrl":"javascript:alert(1)"},{"context":"status","state":"SUCCESS","targetUrl":"data:text/html,x"},
		{"context":"plain","state":"SUCCESS","targetUrl":"http://ci/1"}]}}}`)
	urls := make([]string, len(got.Checks.Runs))
	for i, c := range got.Checks.Runs {
		urls[i] = c.URL
	}
	assert.Equal(t, []string{"", "", "http://ci/1"}, urls)
	assert.Empty(t, got.Checks.Failures[0].URL)
}

func TestFetchPRStatuses_CheckCounts_DecideState(t *testing.T) {
	for name, tc := range map[string]struct{ counts, want string }{
		"no checks":               {``, "none"},
		"only skipped":            {`{"state":"SKIPPED","count":2},{"state":"NEUTRAL","count":1}`, "success"},
		"passed and skipped":      {`{"state":"SUCCESS","count":1},{"state":"SKIPPED","count":2}`, "success"},
		"one queued":              {`{"state":"SUCCESS","count":1},{"state":"QUEUED","count":1}`, "pending"},
		"failed while one runs":   {`{"state":"CANCELLED","count":1},{"state":"IN_PROGRESS","count":1}`, "failure"},
		"a state we do not know":  {`{"state":"SUCCESS","count":1},{"state":"BRAND_NEW","count":1}`, "pending"},
		"waiting for a user's ok": {`{"state":"ACTION_REQUIRED","count":1}`, "failure"},
	} {
		t.Run(name, func(t *testing.T) {
			got := fetchOne(t, `{"statusCheckRollup":{"contexts":{"checkRunCountsByState":[`+tc.counts+`],"statusContextCountsByState":null,"nodes":[]}}}`)
			assert.Equal(t, tc.want, got.Checks.State)
		})
	}
}

func TestFetchPRStatuses_FailuresOnLaterPage_AreRead(t *testing.T) {
	client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
		if req.Variables["id"] == nil {
			return `{"data":{"a0":{"pullRequest":{"id":"PR_1","statusCheckRollup":{"contexts":{"checkRunCountsByState":[{"state":"SUCCESS","count":149},{"state":"FAILURE","count":1}],
				"pageInfo":{"hasNextPage":true,"endCursor":"k1"},"nodes":[{"name":"ok","conclusion":"SUCCESS"}]}}}}}}`
		}
		return `{"data":{"node":{"statusCheckRollup":{"contexts":{"pageInfo":{"hasNextPage":true,"endCursor":"k2"},"nodes":[{"name":"bad","conclusion":"FAILURE"}]}}}}}`
	})
	got, err := FetchPRStatuses(context.Background(), client, prIDs(1))
	require.NoError(t, err)
	require.Len(t, *requests, 2, "stops once every failure is known")
	assert.Equal(t, "k1", (*requests)[1].Variables["checks"])
	assert.Equal(t, 150, got[0].Checks.Total)
	assert.Equal(t, []model.PRCheck{{Name: "bad", Result: "failed", State: "failure"}}, got[0].Checks.Failures)
}

func TestFetchPRStatuses_ManyFailures_ListsTwenty(t *testing.T) {
	nodes := strings.TrimSuffix(strings.Repeat(`{"name":"bad","conclusion":"FAILURE"},`, 30), ",")
	got := fetchOne(t, `{"id":"PR_1","statusCheckRollup":{"contexts":{"checkRunCountsByState":[{"state":"FAILURE","count":130}],"pageInfo":{"hasNextPage":true},"nodes":[`+nodes+`]}}}`)
	assert.Len(t, got.Checks.Failures, maxFailures)
	assert.Equal(t, 130, got.Checks.Failed)
}

// headPR is a pull request as the lookup reads it, from the branch "feat" unless branch says otherwise.
func headPR(base string, number int, state, created, head, branch string) string {
	owner, repo, _ := strings.Cut(base, "/")
	headRepo := "null"
	if head != "" {
		headRepo = fmt.Sprintf(`{"nameWithOwner":%q}`, head)
	}
	return fmt.Sprintf(`{"number":%d,"state":%q,"createdAt":"2026-01-%sT00:00:00Z","headRefName":%q,"headRepository":%s,
		"repository":{"name":%q,"nameWithOwner":%q,"isFork":%t,"owner":{"login":%q}}}`,
		number, state, created, branch, headRepo, repo, base, owner != "up", owner)
}

func TestLookupPRs_HeadBranch_FindsItsPullRequest(t *testing.T) {
	list := func(prs ...string) string { return `{"nodes":[` + strings.Join(prs, ",") + `]}` }
	for name, tc := range map[string]struct {
		branch, repository string
		want               *model.PRID
	}{
		"open against the upstream of a fork": {"feat",
			`"ref":{"open":` + list(headPR("up/app", 7, "OPEN", "02", "Me/App", "feat")) + `}`,
			&model.PRID{Owner: "up", Repo: "app", Number: 7}},
		"another fork's branch of the same name": {"feat",
			`"ref":null,"pullRequests":` + list(headPR("me/app", 8, "OPEN", "02", "other/app", "feat")) + `,"parent":{"nameWithOwner":"up/app","pullRequests":` + list(headPR("up/app", 9, "OPEN", "02", "other/app", "feat")) + `}`,
			nil},
		"a head repository that is gone": {"feat",
			`"pullRequests":` + list(headPR("me/app", 8, "CLOSED", "02", "", "feat")), nil},
		"deleted after its merge, used twice": {"feat",
			`"ref":null,"pullRequests":` + list(headPR("me/app", 3, "MERGED", "05", "me/app", "feat"), headPR("me/app", 2, "MERGED", "01", "me/app", "feat")),
			&model.PRID{Owner: "me", Repo: "app", Number: 3}},
		"deleted after its merge upstream": {"feat",
			`"ref":null,"parent":{"nameWithOwner":"up/app","pullRequests":` + list(headPR("up/app", 9, "MERGED", "02", "me/app", "feat")) + `}`,
			&model.PRID{Owner: "up", Repo: "app", Number: 9}},
		"open is preferred to newer": {"feat",
			`"ref":{"open":` + list(headPR("me/app", 4, "OPEN", "01", "me/app", "feat")) + `},"pullRequests":` + list(headPR("me/app", 5, "CLOSED", "09", "me/app", "feat")),
			&model.PRID{Owner: "me", Repo: "app", Number: 4}},
		"newest of the open ones": {"feat",
			`"ref":{"open":` + list(headPR("me/app", 4, "OPEN", "01", "me/app", "feat"), headPR("up/app", 1, "OPEN", "03", "me/app", "feat")) + `}`,
			&model.PRID{Owner: "up", Repo: "app", Number: 1}},
		"a stranger pulling the branch into their fork": {"feat",
			`"ref":{"open":` + list(headPR("stranger/app", 1, "OPEN", "03", "me/app", "feat")) + `}`, nil},
		"the default branch, merged": {"main",
			`"ref":{"recent":` + list(headPR("up/app", 1, "MERGED", "03", "me/app", "main")) + `}`, nil},
		"the default branch, open": {"main",
			`"ref":{"open":` + list(headPR("up/app", 1, "OPEN", "03", "me/app", "main")) + `}`,
			&model.PRID{Owner: "up", Repo: "app", Number: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			client, requests := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
				if req.Variables["branch0"] == nil {
					return answerPRs(req)
				}
				return `{"data":{"a0":{"nameWithOwner":"me/app","defaultBranchRef":{"name":"main"},` + tc.repository + `}}}`
			})
			got, err := LookupPRs(context.Background(), client, []model.PRHead{{Owner: "ME", Repo: "app", Branch: tc.branch}})
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, "refs/heads/"+tc.branch, (*requests)[0].Variables["ref0"])
			if tc.want == nil {
				assert.Nil(t, got[0])
				assert.Len(t, *requests, 1)
				return
			}
			require.NotNil(t, got[0])
			assert.Equal(t, *tc.want, got[0].PRID)
		})
	}
}

func TestLookupPRs_SomeWithoutPullRequest_StaysAligned(t *testing.T) {
	client, _ := fakeGraphQL(t, func(_ http.ResponseWriter, req prStatusRequest) string {
		if req.Variables["branch0"] == nil {
			return answerPRs(req)
		}
		return `{"data":{"a0":null,"a1":{"nameWithOwner":"me/app","pullRequests":{"nodes":[` + headPR("me/app", 6, "OPEN", "01", "me/app", "feat") + `]}},"a2":{"nameWithOwner":"me/app"}},
			"errors":[{"type":"NOT_FOUND","path":["a0"],"message":"Could not resolve to a Repository"},{"message":"timed out"}]}`
	})
	got, err := LookupPRs(context.Background(), client, []model.PRHead{{Owner: "me", Repo: "gone", Branch: "x"}, {Owner: "me", Repo: "app", Branch: "feat"}, {Owner: "me", Repo: "app", Branch: "y"}})
	assert.ErrorContains(t, err, "timed out")
	require.Len(t, got, 3)
	assert.Nil(t, got[0])
	require.NotNil(t, got[1])
	assert.Equal(t, "PR 6", got[1].Title)
	assert.Nil(t, got[2])
}

func TestLookupPRs_RateLimited_StopsAsking(t *testing.T) {
	client, requests := fakeGraphQL(t, func(http.ResponseWriter, prStatusRequest) string {
		return `{"errors":[{"type":"RATE_LIMITED","message":"slow down"}]}`
	})
	got, err := LookupPRs(context.Background(), client, make([]model.PRHead, prsPerQuery+1))
	assert.True(t, isRateLimit(err))
	assert.Len(t, got, prsPerQuery+1)
	assert.Len(t, *requests, 1)
}

func TestVersion_ChangedField_ChangesHash(t *testing.T) {
	status := func() *model.PRStatus {
		return &model.PRStatus{Title: "T", State: "open", HeadSHA: "abc", BaseBranch: "main", Checks: model.PRChecks{
			State: "failure", Total: 2, Failed: 2, Failures: []model.PRCheck{{Name: "a", State: "failure"}, {Name: "b", State: "failure"}},
		}}
	}
	base := status().Version()
	assert.Len(t, base, 16)
	for name, change := range map[string]func(*model.PRStatus){
		"state":      func(s *model.PRStatus) { s.State = "merged" },
		"draft":      func(s *model.PRStatus) { s.IsDraft = true },
		"head":       func(s *model.PRStatus) { s.HeadSHA = "def" },
		"branch":     func(s *model.PRStatus) { s.HeadBranch = "other" },
		"base":       func(s *model.PRStatus) { s.BaseBranch = "dev" },
		"title":      func(s *model.PRStatus) { s.Title = "U" },
		"conflicts":  func(s *model.PRStatus) { s.HasConflicts = true },
		"decision":   func(s *model.PRStatus) { s.ReviewDecision = "approved" },
		"threads":    func(s *model.PRStatus) { s.ThreadCount++ },
		"unresolved": func(s *model.PRStatus) { s.UnresolvedCount++ },
		"capped":     func(s *model.PRStatus) { s.UnresolvedCapped = true },
		"comments":   func(s *model.PRStatus) { s.CommentCount++ },
		"reviews":    func(s *model.PRStatus) { s.ReviewCount++ },
		"checks":     func(s *model.PRStatus) { s.Checks.Pending++ },
		"failure":    func(s *model.PRStatus) { s.Checks.Failures[0].Name = "c" },
		"run":        func(s *model.PRStatus) { s.Checks.Runs = []model.PRCheck{{Name: "d", State: "queued"}} },
		"rerun":      func(s *model.PRStatus) { s.Checks.Failures[0].URL = "https://ci/2" },
	} {
		t.Run(name, func(t *testing.T) {
			s := status()
			change(s)
			assert.NotEqual(t, base, s.Version())
		})
	}
}

func TestVersion_UnimportantChange_KeepsHash(t *testing.T) {
	a := &model.PRStatus{State: "open", Mergeable: "mergeable", UpdatedAt: "2026-01-01T00:00:00Z", Checks: model.PRChecks{
		Failures: []model.PRCheck{{Name: "a", State: "failure"}, {Name: "b", State: "failure"}},
	}}
	b := &model.PRStatus{State: "open", Mergeable: "unknown", UpdatedAt: "2026-01-01T00:00:00Z", Checks: model.PRChecks{
		Failures: []model.PRCheck{{Name: "b", State: "failure"}, {Name: "a", State: "failure"}},
	}}
	assert.Equal(t, a.Version(), b.Version())
}

func TestPRID_MixedCase_KeyIsLowerCase(t *testing.T) {
	id := model.PRID{Owner: "Me", Repo: "App", Number: 5}
	assert.Equal(t, "Me/App#5", id.String())
	assert.Equal(t, "me/app#5", id.Key())
}
