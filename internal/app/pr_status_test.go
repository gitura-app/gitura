package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"app/internal/ghapi"
	"app/internal/model"
	"app/internal/testgithub"
)

// signInWithToken signs a in as useToken does, without the database a refreshed token is saved in.
func signInWithToken(t *testing.T, a *App, token string) {
	t.Helper()
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	client, err := ghapi.NewClientFrom(ts, token)
	require.NoError(t, err)
	a.account.Store(&account{client: client, tokens: ts, scope: token})
}

// statusApp returns an App signed in to a GitHub whose GraphQL API answers with what answer returns, and what counts
// the requests it got.
func statusApp(t *testing.T, answer func() string) (a *App, requests func() int) {
	t.Helper()
	var mu sync.Mutex
	n := 0
	testgithub.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		n++
		assert.Equal(t, "/graphql", r.URL.Path)
		assert.Equal(t, "Bearer tok", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(answer()))
	}))
	a = New("")
	a.ctx = t.Context()
	signInWithToken(t, a, "tok")
	return a, func() int {
		mu.Lock()
		defer mu.Unlock()
		return n
	}
}

func answering(body string) func() string { return func() string { return body } }

func prNumbers(n int) []model.PRID {
	ids := make([]model.PRID, n)
	for i := range ids {
		ids[i] = model.PRID{Owner: "o", Repo: "r", Number: i + 1}
	}
	return ids
}

func TestPRStatuses_InvalidQuery_IsRefusedWithoutAskingGitHub(t *testing.T) {
	head := model.PRHead{Owner: "o", Repo: "r", Branch: "feat"}
	for name, q := range map[string]model.PRStatusQuery{
		"too many pull requests": {PRs: prNumbers(maxStatuses + 1)},
		"too many branches":      {Heads: slices.Repeat([]model.PRHead{head}, maxStatuses+1)},
		"no owner":               {PRs: []model.PRID{{Repo: "r", Number: 1}}},
		"owner with a slash":     {PRs: []model.PRID{{Owner: "o/x", Repo: "r", Number: 1}}},
		"repo that climbs":       {PRs: []model.PRID{{Owner: "o", Repo: "..", Number: 1}}},
		"number zero":            {PRs: []model.PRID{{Owner: "o", Repo: "r"}}},
		"one bad among good":     {PRs: append(prNumbers(2), model.PRID{Owner: "o", Repo: "r?", Number: 1})},
		"branch without a name":  {Heads: []model.PRHead{head, {Owner: "o", Repo: "r"}}},
		"branch of no repo":      {Heads: []model.PRHead{{Owner: "o", Branch: "feat"}}},
		"branch, bad owner":      {Heads: []model.PRHead{{Owner: "o x", Repo: "r", Branch: "feat"}}},
	} {
		t.Run(name, func(t *testing.T) {
			a, requests := statusApp(t, answering(`{"data":{}}`))
			_, err := a.PRStatuses(q)
			assert.ErrorContains(t, err, "validation:")
			assert.Zero(t, requests())
		})
	}
}

func TestPRStatuses_AsManyAsAllowed_AreAsked(t *testing.T) {
	a, _ := statusApp(t, answering(`{"data":{}}`))
	got, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(maxStatuses)})
	require.NoError(t, err)
	assert.Len(t, got.PRs, maxStatuses)
}

func TestPRStatuses_NotSignedIn_ReturnsAuthError(t *testing.T) {
	a, requests := statusApp(t, answering(`{"data":{}}`))
	a.clearToken()
	_, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(1)})
	assert.ErrorContains(t, err, "auth:")
	assert.Zero(t, requests())
}

func TestPRStatuses_NothingAsked_ReturnsEmptyLists(t *testing.T) {
	a, requests := statusApp(t, answering(`{"data":{}}`))
	got, err := a.PRStatuses(model.PRStatusQuery{})
	require.NoError(t, err)
	assert.Equal(t, model.PRStatusResult{PRs: []*model.PRStatus{}, Heads: []*model.PRStatus{}}, got)
	assert.Zero(t, requests())
}

func TestPRStatuses_UnknownPullRequest_IsNilWithoutError(t *testing.T) {
	a, _ := statusApp(t, answering(`{"data":{"a0":null,"a1":{"pullRequest":{"title":"T","state":"OPEN"}}},"errors":[{"type":"NOT_FOUND","path":["a0"],"message":"gone"}]}`))
	got, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(2)})
	require.NoError(t, err)
	assert.Empty(t, got.Error)
	require.Len(t, got.PRs, 2)
	assert.Nil(t, got.PRs[0])
	assert.Equal(t, "T", got.PRs[1].Title)
}

func TestPRStatuses_PartialFailure_PutsTheReasonInError(t *testing.T) {
	a, _ := statusApp(t, answering(`{"data":{"a0":{"pullRequest":{"title":"T"}},"a1":null},"errors":[{"path":["a1"],"message":"went wrong"}]}`))
	got, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(2)})
	require.NoError(t, err)
	assert.Contains(t, got.Error, "went wrong")
	assert.NotNil(t, got.PRs[0])
	assert.Nil(t, got.PRs[1])
}

func TestPRStatuses_BranchesFail_KeepsThePullRequests(t *testing.T) {
	first := true
	a, _ := statusApp(t, func() string {
		if first {
			first = false
			return `{"data":{"a0":{"pullRequest":{"title":"T"}}}}`
		}
		return `{"errors":[{"message":"went wrong"}]}`
	})
	got, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(1), Heads: []model.PRHead{{Owner: "o", Repo: "r", Branch: "feat"}}})
	require.NoError(t, err)
	assert.Contains(t, got.Error, "went wrong")
	assert.Equal(t, "T", got.PRs[0].Title)
	assert.Equal(t, []*model.PRStatus{nil}, got.Heads)
}

func TestPRStatuses_NothingRead_ReturnsTheError(t *testing.T) {
	a, _ := statusApp(t, answering(`{"errors":[{"message":"went wrong"}]}`))
	_, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(1)})
	assert.ErrorContains(t, err, "went wrong")
}

func TestPRStatuses_Watch_ReportsChangesOnlyWhenAsked(t *testing.T) {
	for _, watch := range []bool{false, true} {
		t.Run(fmt.Sprintf("watch %t", watch), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var title atomic.Value
				title.Store("before")
				a, requests := statusApp(t, func() string {
					return fmt.Sprintf(`{"data":{"a0":{"pullRequest":{"title":%q,"state":"OPEN"}}}}`, title.Load())
				})
				var cancel context.CancelFunc
				a.ctx, cancel = context.WithCancel(t.Context())
				a.PRPoll = time.Minute
				var updates []any
				a.Emit = func(name string, data any) {
					assert.Equal(t, "pr:updated", name)
					updates = append(updates, data)
				}

				_, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(1), Watch: watch})
				require.NoError(t, err)
				title.Store("after")
				time.Sleep(3 * time.Minute)
				synctest.Wait()

				if watch {
					require.Len(t, updates, 1)
					got, ok := updates[0].(model.PRUpdate)
					require.True(t, ok)
					assert.Equal(t, []any{"o", "r", 1, "after"}, []any{got.Owner, got.Repo, got.Number, got.Status.Title})
				} else {
					assert.Empty(t, updates)
					assert.Equal(t, 1, requests())
				}
				cancel()
				synctest.Wait()
			})
		})
	}
}
