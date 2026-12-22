package feature_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/inbox"
	imodel "app/internal/model"
	"app/models"
	"app/tests"
)

func githubUser(t *testing.T, c *laraveltest.Client, id int64, login string) *models.User {
	t.Helper()
	u := models.User{GitHubID: &id, Login: login}
	require.NoError(t, model.Create(c.Context(), &u))
	return &u
}

func postItem(t *testing.T, c *laraveltest.Client, user int64) imodel.InboxItem {
	t.Helper()
	it, _, err := inbox.NewStore(user).Post(c.Context(), imodel.InboxPost{
		Source: "Nightly", Title: "Approve deploy", Actions: []imodel.InboxAction{{ID: "go", Label: "Go"}},
	})
	require.NoError(t, err)
	return it
}

func TestInbox_Server_UsersReachOnlyTheirOwnItems(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	it := postItem(t, c, alice.ID)

	c.ActingAs(alice).GetJSON("/ui/inbox/items").AssertOK().AssertJSONCount("", 1)
	c.ActingAs(bob).GetJSON("/ui/inbox/items").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(bob).GetJSON("/ui/inbox/items/"+it.ID).AssertNotFound().AssertJSONPath("message", "notfound: no such inbox item")
	c.ActingAs(bob).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"}).AssertNotFound()
	c.ActingAs(bob).GetJSON("/ui/inbox/count").AssertOK().AssertJSON(0)
}

func TestInbox_ServerRespond_ActionsTheItem(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	it := postItem(t, c, alice.ID)

	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"}).
		AssertOK().AssertJSONPath("status", inbox.StatusActioned)
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "nope"}).
		AssertStatus(422)
	c.ActingAs(alice).PostJSON("/ui/inbox/items/"+it.ID+"/dismiss", nil).AssertNoContent()
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+it.ID).AssertOK().AssertJSONPath("status", inbox.StatusDone)
}

func TestInbox_ServerOrigin_PostedByAnAgentReachesThePage(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	plain := postItem(t, c, alice.ID)
	_, agent := signIn(t, c, alice)
	status, result := callTool(t, c, agent.AccessToken, "post_inbox_item", map[string]any{
		"source": "Triage", "title": "Merge it?", "repo": "Acme/API",
		"session": map[string]any{"app": "t3", "id": "thr_1", "url": "https://t3.example/thr_1"},
	})
	require.Equal(t, http.StatusOK, status)
	require.False(t, result.IsError, result.text())

	var items []map[string]any
	require.NoError(t, json.Unmarshal([]byte(c.ActingAs(alice).GetJSON("/ui/inbox/items").AssertOK().Body), &items))
	require.Len(t, items, 2)
	posted := items[slices.IndexFunc(items, func(it map[string]any) bool { return it["id"] != plain.ID })]
	id, ok := posted["id"].(string)
	require.True(t, ok)
	assert.Equal(t, "Acme/API", posted["repo"])
	c.ActingAs(alice).GetJSON("/ui/inbox/items/"+id).AssertOK().AssertJSONPath("repo", "Acme/API").
		AssertJSONPath("session.app", "t3").AssertJSONPath("session.id", "thr_1").AssertJSONPath("session.url", "https://t3.example/thr_1")

	var bare map[string]any
	require.NoError(t, json.Unmarshal([]byte(c.ActingAs(alice).GetJSON("/ui/inbox/items/"+plain.ID).AssertOK().Body), &bare))
	assert.NotContains(t, bare, "repo")
	assert.NotContains(t, bare, "session")
}

func TestInbox_ServerGuest_Returns401(t *testing.T) {
	tests.New(t).GetJSON("/ui/inbox/items").AssertUnauthorized()
}
