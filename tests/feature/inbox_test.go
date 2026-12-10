package feature_test

import (
	"testing"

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

func TestInbox_ServerGuest_Returns401(t *testing.T) {
	tests.New(t).GetJSON("/ui/inbox/items").AssertUnauthorized()
}
