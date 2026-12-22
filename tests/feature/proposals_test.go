package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	imodel "app/internal/model"
	"app/internal/testgithub"
	"app/models"
	"app/tests"
)

// proposeAs has the agent holding token propose "Because" on thread, and returns the proposal's ID.
func proposeAs(t *testing.T, c *laraveltest.Client, token string, thread int64) string {
	t.Helper()
	status, res := callTool(t, c, token, "propose_replies", map[string]any{
		"pr": "o/r#1", "source": "Agent", "replies": []any{map[string]any{"thread_id": thread, "body": "Because"}},
	})
	require.Equal(t, http.StatusOK, status)
	require.False(t, res.IsError, res.text())
	var out struct {
		Proposals []struct {
			ID string `json:"id"`
		} `json:"proposals"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.text()), &out))
	return out.Proposals[0].ID
}

func TestProposals_AgentProposes_OnlyItsUserSeesAndPosts(t *testing.T) {
	c := tests.New(t)
	alice, bob := tokenUser(t, c, 1, "alice"), tokenUser(t, c, 2, "bob")
	_, tok := signIn(t, c, alice)
	_, bobs := signIn(t, c, bob)
	talk := &testgithub.Talk{}
	thread := talk.Say("ann", "Why?", 0)
	testgithub.Serve(t, talk)
	id := proposeAs(t, c, tok.AccessToken, thread)

	c.ActingAs(bob).GetJSON("/ui/proposals").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(bob).PostJSON("/ui/proposals/"+id+"/post", map[string]any{"body": "mine now"}).AssertNotFound()
	c.ActingAs(bob).DeleteJSON("/ui/proposals/" + id).AssertNotFound()
	_, res := callTool(t, c, bobs.AccessToken, "withdraw_reply_proposal", map[string]any{"id": id})
	assert.True(t, res.IsError)
	assert.Len(t, talk.Comments(), 1)

	list := c.ActingAs(alice).GetJSON("/ui/proposals?owner=O&repo=r&number=1&status=open").AssertOK().AssertJSONCount("", 1)
	list.AssertJSONPath("0.body", "Because").AssertJSONPath("0.source", "Agent")
	c.ActingAs(alice).GetJSON("/ui/proposals?owner=o&repo=r&number=2").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(alice).PostJSON("/ui/proposals/"+id+"/post", map[string]any{"body": " "}).AssertUnprocessable()
	c.ActingAs(alice).PostJSON("/ui/proposals/"+id+"/post", map[string]any{"body": "Because.", "resolve": true}).
		AssertOK().AssertJSONPath("proposal.status", "posted")

	comments := talk.Comments()
	require.Len(t, comments, 2)
	assert.Equal(t, []string{"alice", "Because."}, []string{comments[1].Author, comments[1].Body})
	assert.True(t, talk.Resolved(thread))
	c.ActingAs(alice).PostJSON("/ui/proposals/"+id+"/post", map[string]any{"body": "twice"}).AssertStatus(http.StatusConflict)
	c.ActingAs(alice).DeleteJSON("/ui/proposals/" + id).AssertNoContent()
	assert.Len(t, talk.Comments(), 2)
}

func TestProposals_Guest_Returns401(t *testing.T) {
	c := tests.New(t)
	c.GetJSON("/ui/proposals").AssertUnauthorized()
	c.PostJSON("/ui/proposals/x/post", map[string]string{"body": "x"}).AssertUnauthorized()
	c.DeleteJSON("/ui/proposals/x").AssertUnauthorized()
}

func TestProposals_AgentToken_CannotPostItsOwn(t *testing.T) {
	c := tests.New(t)
	alice := tokenUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)
	talk := &testgithub.Talk{}
	thread := talk.Say("ann", "Why?", 0)
	testgithub.Serve(t, talk)
	id := proposeAs(t, c, tok.AccessToken, thread)

	agent := c.WithHeader("Authorization", "Bearer "+tok.AccessToken)
	agent.PostJSON("/api/proposals/"+id+"/post", map[string]string{"body": "x"}).AssertUnauthorized()
	agent.PostJSON("/ui/proposals/"+id+"/post", map[string]string{"body": "x"}).AssertUnauthorized()

	assert.Len(t, talk.Comments(), 1)
}

func TestMCPPullRequests_SignInFromBeforeTheScope_IsRefused(t *testing.T) {
	c := tests.New(t)
	alice := tokenUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)
	talk := &testgithub.Talk{}
	talk.Say("ann", "private words", 0)
	testgithub.Serve(t, talk)
	args := map[string]any{"pr": "o/r#1"}
	_, res := callTool(t, c, tok.AccessToken, "list_review_threads", args)
	require.False(t, res.IsError, res.text())
	require.Contains(t, res.text(), "private words")

	_, err := model.Query[models.OAuthToken]().WhereEq("user_id", alice.ID).Update(c.Context(), db.Values{"scope": models.ScopeMCP})
	require.NoError(t, err)

	for _, tool := range []string{"list_review_threads", "get_pull_request", "propose_replies"} {
		_, res = callTool(t, c, tok.AccessToken, tool, args)
		assert.True(t, res.IsError, tool)
		assert.Contains(t, res.text(), "sign in again", tool)
	}
	_, res = callTool(t, c, tok.AccessToken, "list_inbox_items", map[string]any{})
	assert.False(t, res.IsError, "what it was allowed before still works")
}

func TestExchangeAppToken_AppFromBeforeTheScope_GivesAgentsNoMore(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	ctx := c.Context()
	client := registerClient(t, c)
	for _, scope := range []struct{ app, agent string }{
		{models.ScopeApp, models.ScopeMCP},
		{models.ScopeApp + " " + models.ScopePRs, models.ScopeMCP + " " + models.ScopePRs},
	} {
		code, err := models.IssueOAuthCode(ctx, alice.ID, client, redirect, challenge(verifier), scope.app)
		require.NoError(t, err)
		app, err := models.ExchangeOAuthCode(ctx, client, code, redirect, verifier)
		require.NoError(t, err)

		agent, err := models.ExchangeAppToken(ctx, app.Access, client)
		require.NoError(t, err)
		got, ok, err := models.OAuthAccess(ctx, agent.Access)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, scope.agent, got.Scope)
	}
}

func TestPRStatus_ServerUsers_AskWithTheirOwnToken(t *testing.T) {
	c := tests.New(t)
	alice, bob := tokenUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	testgithub.Serve(t, &testgithub.Talk{})
	query := imodel.PRStatusQuery{PRs: []imodel.PRID{{Owner: "o", Repo: "r", Number: 1}}, Watch: true}

	c.ActingAs(alice).PostJSON("/ui/prs/status", query).AssertOK().AssertJSONPath("prs.0.title", "Talk")
	c.ActingAs(bob).PostJSON("/ui/prs/status", query).AssertUnauthorized()
}

func TestProposals_EventsAndAttempts_StayWithTheirUser(t *testing.T) {
	c := tests.New(t)
	alice, bob := tokenUser(t, c, 1, "alice"), tokenUser(t, c, 2, "bob")
	_, tok := signIn(t, c, alice)
	_, bobs := signIn(t, c, bob)
	talk := &testgithub.Talk{}
	thread := talk.Say("ann", "Why?", 0)
	testgithub.Serve(t, talk)
	id := proposeAs(t, c, tok.AccessToken, thread)
	// GitHub takes alice's reply, but its answer and the lookup after it are lost.
	talk.Break = func(r *http.Request) (int, bool) {
		lost := strings.HasSuffix(r.URL.Path, "/pulls/1/comments")
		return map[bool]int{true: http.StatusBadGateway}[lost], r.Method == http.MethodPost
	}
	c.ActingAs(alice).PostJSON("/ui/proposals/"+id+"/post", map[string]any{"body": "Because"}).AssertStatus(http.StatusFailedDependency)
	talk.Break = nil

	_, res := callTool(t, c, bobs.AccessToken, "wait_for_reply_events", map[string]any{"after_seq": 0, "timeout_seconds": 1})
	require.False(t, res.IsError, res.text())
	assert.NotContains(t, res.text(), id)

	bobsID := proposeAs(t, c, bobs.AccessToken, thread)
	c.ActingAs(bob).PostJSON("/ui/proposals/"+bobsID+"/post", map[string]any{"body": "Because"}).AssertOK()
	require.Len(t, talk.Comments(), 3, "alice's attempt is no reason to hold back bob's reply")
	assert.Equal(t, "bob", talk.Comments()[2].Author)

	c.ActingAs(alice).PostJSON("/ui/proposals/"+id+"/post", map[string]any{"body": "Because"}).AssertOK()
	assert.Len(t, talk.Comments(), 3, "bob's post must not clear alice's attempt")
}
