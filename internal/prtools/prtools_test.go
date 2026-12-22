package prtools_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"app/internal/ghapi"
	"app/internal/guide"
	"app/internal/model"
	"app/internal/proposal"
	"app/internal/prtools"
	"app/internal/review"
	"app/internal/testdb"
	"app/internal/testgithub"
)

// agent is an MCP client on the pull request tools of a user signed in as "me" to talk.
type agent struct {
	t         *testing.T
	session   *mcp.ClientSession
	proposals *proposal.Store
	talk      *testgithub.Talk
}

func newAgent(t *testing.T) *agent {
	t.Helper()
	ctx, user := testdb.Context(t)
	talk := &testgithub.Talk{}
	testgithub.Serve(t, talk)
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "me"})
	client, err := ghapi.NewClientFrom(ts, t.Name())
	require.NoError(t, err)
	graphQL := func() *http.Client { return ghapi.NewHTTPClientFrom(ts, t.Name()) }
	store := proposal.NewStore(user)
	server := guide.NewMCPServer(guide.NewStore(user), nil, prtools.MCPTools(prtools.Workspace{
		Proposals: store,
		Reviews: review.NewSessions(review.Deps{
			Ctx: ctx, User: user, HTTP: graphQL,
			Client:  func() *github.Client { return client },
			Login:   func() (string, error) { return "me", nil },
			Ignored: func() map[string]struct{} { return map[string]struct{}{"bot": {}} },
			Emit:    func(string, ...any) {},
		}),
		Statuses: func(q model.PRStatusQuery) (model.PRStatusResult, error) {
			prs, err := ghapi.FetchPRStatuses(ctx, graphQL(), q.PRs)
			out := model.PRStatusResult{PRs: prs}
			for _, h := range q.Heads {
				var found *model.PRStatus
				if h == (model.PRHead{Owner: "o", Repo: "r", Branch: "feat"}) {
					found = &model.PRStatus{PRID: model.PRID{Owner: "o", Repo: "r", Number: 1}, Title: "Talk"}
				}
				out.Heads = append(out.Heads, found)
			}
			if q.PRs != nil && q.PRs[0].Repo == "partly" {
				out.PRs = []*model.PRStatus{{PRID: model.PRID{Owner: "o", Repo: "r", Number: 1}}}
				out.Error, err = "github: couldn't read the checks", nil
			}
			return out, err
		},
	}))
	serverSide, clientSide := mcp.NewInMemoryTransports()
	_, err = server.Connect(ctx, serverSide, nil)
	require.NoError(t, err)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent"}, nil).Connect(ctx, clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return &agent{t, session, store, talk}
}

// call calls tool and decodes its answer into out; it returns the tool's error, "" when it succeeded.
func (a *agent) call(tool string, args map[string]any, out any) string {
	a.t.Helper()
	res, err := a.session.CallTool(a.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(a.t, err)
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		return text
	}
	if out != nil {
		require.NoError(a.t, json.Unmarshal([]byte(text), out))
	}
	return ""
}

type threads struct {
	Total   int `json:"total"`
	Threads []struct {
		ID       int64 `json:"id"`
		Comments []struct {
			Author string `json:"author"`
			Body   string `json:"body"`
		} `json:"comments"`
		DiffHunk string               `json:"diff_hunk"`
		Resolved bool                 `json:"resolved"`
		Proposal *model.ReplyProposal `json:"proposal"`
	} `json:"threads"`
}

func TestMCPTools_Names_MatchTheListCallersRestrict(t *testing.T) {
	a := newAgent(t)
	var got []string
	for tool, err := range a.session.Tools(t.Context(), nil) {
		require.NoError(t, err)
		if !strings.Contains(tool.Name, "review") || tool.Name == "list_review_threads" {
			got = append(got, tool.Name)
		}
	}
	for _, name := range prtools.Tools {
		assert.Contains(t, got, name)
	}
	guideTools := []string{"add_stops", "wait_for_events", "send_message"}
	assert.ElementsMatch(t, append(guideTools, prtools.Tools...), got, "a tool that reads GitHub must be in prtools.Tools")
}

func TestGetPullRequest_ByReferenceOrBranch_DescribesIt(t *testing.T) {
	a := newAgent(t)
	for _, args := range []map[string]any{{"pr": "o/r#1"}, {"pr": "https://github.com/o/r/pull/1"}, {"repo": "o/r", "branch": "feat"}} {
		var got struct {
			Found  bool           `json:"found"`
			Body   string         `json:"body"`
			Status model.PRStatus `json:"status"`
		}
		require.Empty(t, a.call("get_pull_request", args, &got), args)
		assert.True(t, got.Found)
		assert.Equal(t, "The description", got.Body)
		assert.Equal(t, "Talk", got.Status.Title)
	}
	var none struct {
		Found bool `json:"found"`
	}
	require.Empty(t, a.call("get_pull_request", map[string]any{"repo": "o/r", "branch": "other"}, &none))
	assert.False(t, none.Found)
	for _, args := range []map[string]any{{}, {"pr": "o/r#1", "branch": "feat"}, {"repo": "o/r"}, {"repo": "r", "branch": "b"}, {"pr": "o/r"}} {
		assert.Contains(t, a.call("get_pull_request", args, nil), "validation:", args)
	}
}

func TestGetPullRequest_StatusReadInPart_SaysSo(t *testing.T) {
	a := newAgent(t)
	var got struct {
		Warning string `json:"warning"`
	}
	require.Empty(t, a.call("get_pull_request", map[string]any{"pr": "o/partly#1"}, &got))
	assert.Equal(t, "github: couldn't read the checks", got.Warning)
}

func TestListReviewThreads_ResolvedAndIgnored_LeavesThemOut(t *testing.T) {
	a := newAgent(t)
	first := a.talk.Say("ann", "Why?", 0)
	a.talk.Say("me", "Because.", first)
	a.talk.Say("bot", "noise", 0)
	second := a.talk.Say("ann", "Typo", 0)

	var got threads
	require.Empty(t, a.call("list_review_threads", map[string]any{"pr": "o/r#1"}, &got))
	assert.Equal(t, 2, got.Total)
	assert.Equal(t, first, got.Threads[0].ID)
	require.Len(t, got.Threads[0].Comments, 2)
	assert.Equal(t, "Because.", got.Threads[0].Comments[1].Body)

	var page threads
	require.Empty(t, a.call("list_review_threads", map[string]any{"pr": "o/r#1", "offset": 1, "limit": 1}, &page))
	assert.Equal(t, 2, page.Total)
	require.Len(t, page.Threads, 1)
	assert.Equal(t, second, page.Threads[0].ID)
	assert.Contains(t, a.call("list_review_threads", map[string]any{"pr": "o/r#1", "limit": 101}, nil), "validation:")
}

func TestProposeReplies_Threads_ReachTheUserAndNeverGitHub(t *testing.T) {
	a := newAgent(t)
	thread := a.talk.Say("ann", "Why?", 0)

	var out struct {
		Proposals []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"proposals"`
		LastSeq int64 `json:"last_seq"`
	}
	require.Empty(t, a.call("propose_replies", map[string]any{
		"pr": "o/r#1", "source": "Agent", "replies": []any{map[string]any{"thread_id": thread, "body": "Fixed in abc", "resolve": true}},
	}, &out))

	require.Len(t, out.Proposals, 1)
	assert.Equal(t, proposal.StatusOpen, out.Proposals[0].Status)
	assert.Len(t, a.talk.Comments(), 1, "only the user posts")
	assert.False(t, a.talk.Resolved(thread))
	var listed threads
	require.Empty(t, a.call("list_review_threads", map[string]any{"pr": "O/R#1"}, &listed))
	require.NotNil(t, listed.Threads[0].Proposal)
	assert.Equal(t, "Fixed in abc", listed.Threads[0].Proposal.Body)

	require.Empty(t, a.call("withdraw_reply_proposal", map[string]any{"id": out.Proposals[0].ID}, nil))
	var events struct {
		Events []model.ProposalEvent `json:"events"`
	}
	require.Empty(t, a.call("wait_for_reply_events", map[string]any{"after_seq": out.LastSeq, "pr": "o/r#1"}, &events))
	require.Len(t, events.Events, 1)
	assert.Equal(t, proposal.KindWithdrawn, events.Events[0].Kind)
}

func TestAgent_UnsubmittedReview_StaysTheUsersOwn(t *testing.T) {
	a := newAgent(t)
	thread := a.talk.Say("ann", "Why?", 0)
	a.talk.Draft("me", "draft reply", thread)
	started := a.talk.Draft("me", "draft thread", 0)

	var got threads
	require.Empty(t, a.call("list_review_threads", map[string]any{"pr": "o/r#1"}, &got))
	require.Equal(t, 1, got.Total)
	assert.Len(t, got.Threads[0].Comments, 1)
	assert.Contains(t, a.call("propose_replies", map[string]any{"pr": "o/r#1", "source": "Agent", "replies": []any{
		map[string]any{"thread_id": started, "body": "x"},
	}}, nil), "notfound:")
}

func TestProposeReplies_UnknownThread_ProposesNothing(t *testing.T) {
	a := newAgent(t)
	thread := a.talk.Say("ann", "Why?", 0)

	msg := a.call("propose_replies", map[string]any{"pr": "o/r#1", "source": "Agent", "replies": []any{
		map[string]any{"thread_id": thread, "body": "x"}, map[string]any{"thread_id": 999, "body": "y"},
	}}, nil)

	assert.Contains(t, msg, "notfound:")
	assert.Contains(t, msg, "999")
	var got struct {
		Proposals []model.ReplyProposal `json:"proposals"`
	}
	require.Empty(t, a.call("list_reply_proposals", map[string]any{}, &got))
	assert.Empty(t, got.Proposals)
}
