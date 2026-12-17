package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/inbox"
	"app/models"
	"app/tests"
)

// replies calls the bridge replies endpoint with token: a GET without body, else a POST of body.
func replies(t *testing.T, c *laraveltest.Client, token string, body any) (int, []inbox.Reply) {
	t.Helper()
	return callReplies(t, c, token, "/mcp/replies?wait=1", body)
}

// callReplies calls target, a bridge replies endpoint, with token: a GET without body, else a POST of body.
func callReplies(t *testing.T, c *laraveltest.Client, token, target string, body any) (int, []inbox.Reply) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		req = httptest.NewRequest(http.MethodPost, target, strings.NewReader(string(b)))
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res := c.Do(req)
	var out struct {
		Replies []inbox.Reply `json:"replies"`
	}
	if res.Status == http.StatusOK {
		require.NoError(t, json.Unmarshal([]byte(res.Body), &out), res.Body)
	}
	return res.Status, out.Replies
}

// postBridged posts an item through token as a bridge does: with bridge_reply in place of reply_command.
func postBridged(t *testing.T, c *laraveltest.Client, token string) models.InboxItem {
	t.Helper()
	status, result := callTool(t, c, token, "post_inbox_item", map[string]any{
		"source": "Nightly", "title": "Approve deploy", "actions": []map[string]any{{"id": "go", "label": "Go"}}, "bridge_reply": true,
	})
	require.Equal(t, http.StatusOK, status)
	require.False(t, result.IsError, result.text())
	it, err := model.Query[models.InboxItem]().OrderByDesc("created_at").First(c.Context())
	require.NoError(t, err)
	return it
}

func TestBridgeReplies_PostedThroughBridge_OnlyThePostingClientGetsAndFinishesThem(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	client, poster := signIn(t, c, alice)
	_, otherHost := signIn(t, c, alice)
	_, bobs := signIn(t, c, bob)

	it := postBridged(t, c, poster.AccessToken)
	assert.Equal(t, client, it.ReplyClient)
	assert.Equal(t, "Claude Code", it.ReplyHost)
	assert.Nil(t, it.ReplyCommand)
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().AssertJSONPath("reply_host", "Claude Code")

	// The bridge is offline: the response waits on the server, and the item stays open.
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"}).
		AssertOK().AssertJSONPath("status", inbox.StatusOpen)

	for name, tok := range map[string]string{"another host": otherHost.AccessToken, "another user": bobs.AccessToken} {
		status, got := replies(t, c, tok, nil)
		assert.Equal(t, http.StatusOK, status, name)
		assert.Empty(t, got, name)
	}
	status, got := replies(t, c, poster.AccessToken, nil)
	require.Equal(t, http.StatusOK, status)
	require.Len(t, got, 1)
	assert.Equal(t, it.ID, got[0].ItemID)
	assert.Contains(t, got[0].Message, "Action: Go (go)")

	done := map[string]any{"id": got[0].ID, "exit_code": 0, "stdout": "sent\n"}
	for name, tok := range map[string]string{"another host": otherHost.AccessToken, "another user": bobs.AccessToken} {
		status, _ := replies(t, c, tok, done)
		assert.Equal(t, http.StatusNotFound, status, name)
	}
	status, _ = replies(t, c, poster.AccessToken, done)
	require.Equal(t, http.StatusNoContent, status)
	status, _ = replies(t, c, poster.AccessToken, done)
	assert.Equal(t, http.StatusNotFound, status, "a reply is finished once")

	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().
		AssertJSONPath("status", inbox.StatusActioned).
		AssertJSONPath("events.2.kind", inbox.KindCommand).
		AssertJSONPath("events.2.output", "sent")
	_, got = replies(t, c, poster.AccessToken, nil)
	assert.Empty(t, got)
}

func TestBridgeReplies_FailedRun_KeepsTheItemOpenWithTheError(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)
	it := postBridged(t, c, tok.AccessToken)
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"}).AssertOK()
	_, got := replies(t, c, tok.AccessToken, nil)
	require.Len(t, got, 1)

	status, _ := replies(t, c, tok.AccessToken, map[string]any{"id": got[0].ID, "exit_code": 2, "stderr": "no such thread"})
	require.Equal(t, http.StatusNoContent, status)
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().
		AssertJSONPath("status", inbox.StatusOpen).
		AssertJSONPath("events.2.error", "no such thread")
}

func TestBridgeReplies_Respond_RunsNothingOnTheServer(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)
	it := postBridged(t, c, tok.AccessToken)

	r, err := inbox.NewStore(alice.ID).Respond(c.Context(), it.ID, "go", "")
	require.NoError(t, err)
	assert.Nil(t, r.Command, "nothing for the server to run")
	n, err := model.Query[models.InboxReply]().WhereEq("item_id", it.ID).Count(c.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
}

func TestBridgeReplies_NoToken_Returns401(t *testing.T) {
	c := tests.New(t)
	status, _ := replies(t, c, "nope", nil)
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestBridgeReplies_StopWhileQueued_NeverRuns(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	_, tok := signIn(t, c, alice)
	it := postBridged(t, c, tok.AccessToken)
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"}).AssertOK()
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().AssertJSONPath("reply_state", inbox.ReplyQueued)
	_, got := replies(t, c, tok.AccessToken, nil)
	require.Len(t, got, 1)

	c.ActingAs(bob).PostJSON("/ui/inbox/items/"+it.ID+"/stop", nil).AssertNotFound()
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/stop", nil).AssertNoContent()

	status, _ := callReplies(t, c, tok.AccessToken, "/mcp/replies/start", map[string]any{"id": got[0].ID})
	assert.Equal(t, http.StatusNotFound, status, "a stopped reply doesn't start")
	_, left := replies(t, c, tok.AccessToken, nil)
	assert.Empty(t, left)
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().
		AssertJSONPath("status", inbox.StatusOpen).
		AssertJSONPath("events.2.error", "The command was stopped.").
		AssertJSONMissingPath("reply_state")
}

func TestBridgeReplies_StopWhileRunning_TellsTheBridge(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)
	it := postBridged(t, c, tok.AccessToken)
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"}).AssertOK()
	_, got := replies(t, c, tok.AccessToken, nil)
	require.Len(t, got, 1)

	status, _ := callReplies(t, c, tok.AccessToken, "/mcp/replies/start", map[string]any{"id": got[0].ID})
	require.Equal(t, http.StatusNoContent, status)
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().AssertJSONPath("reply_state", inbox.ReplyRunning)
	_, waiting := replies(t, c, tok.AccessToken, nil)
	assert.Empty(t, waiting, "a running reply needs nothing from the bridge")
	_, all := callReplies(t, c, tok.AccessToken, "/mcp/replies?all=1", nil)
	require.Len(t, all, 1)
	assert.True(t, all[0].Started)

	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/stop", nil).AssertNoContent()
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().AssertJSONPath("reply_state", inbox.ReplyStopping)
	_, stop := replies(t, c, tok.AccessToken, nil)
	require.Len(t, stop, 1)
	assert.True(t, stop[0].Stop)

	status, _ = replies(t, c, tok.AccessToken, map[string]any{"id": got[0].ID, "exit_code": -1, "cancelled": true})
	require.Equal(t, http.StatusNoContent, status)
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().
		AssertJSONPath("events.2.error", "The command was stopped.").
		AssertJSONMissingPath("reply_state")
}
