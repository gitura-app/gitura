package feature_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.laravel.com/laraveltest"

	"app/internal/guide"
	imodel "app/internal/model"
	"app/tests"
)

func createGuide(t *testing.T, c *laraveltest.Client, user int64) imodel.GuideReview {
	t.Helper()
	tour, err := guide.NormalizeTour(imodel.GuideTour{Title: "Stack", Stops: []imodel.GuideStop{{ID: "a", Title: "A", PR: "acme/api#1"}}})
	require.NoError(t, err)
	r, err := guide.NewStore(user).Create(c.Context(), tour, false, true)
	require.NoError(t, err)
	return r
}

func TestGuides_Server_UsersReachOnlyTheirOwnReviews(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	r := createGuide(t, c, alice.ID)
	path := "/ui/guides/" + r.ID

	c.ActingAs(alice).GetJSON("/ui/guides").AssertOK().AssertJSONCount("", 1)
	c.ActingAs(bob).GetJSON("/ui/guides").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(bob).GetJSON(path).AssertNotFound().AssertJSONPath("message", guide.ErrNotFound.Error())
	c.ActingAs(bob).GetJSON(path + "/export").AssertNotFound()
	c.ActingAs(bob).PostJSON(path+"/verdict", map[string]string{"stop_id": "a", "verdict": "approve"}).AssertNotFound()
	c.ActingAs(bob).PostJSON(path+"/comment", map[string]string{"stop_id": "a", "comment": "x"}).AssertNotFound()
	c.ActingAs(bob).PostJSON(path+"/messages", map[string]string{"body": "hi"}).AssertNotFound()
	c.ActingAs(bob).PostJSON(path+"/finish", nil).AssertNotFound()
	c.ActingAs(bob).DeleteJSON(path).AssertNoContent()

	c.ActingAs(alice).GetJSON(path).AssertOK().
		AssertJSONPath("status", "open").
		AssertJSONPath("last_seq", 0).
		AssertJSONCount("stops", 1)
}

func TestGuides_ServerReview_RecordsVerdictsMessagesAndFinish(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	r := createGuide(t, c, alice.ID)
	path := "/ui/guides/" + r.ID
	as := c.ActingAs(alice)

	as.PostJSON(path+"/verdict", map[string]string{"stop_id": "a", "verdict": "approve", "comment": "lgtm"}).AssertNoContent()
	as.PostJSON(path+"/verdict", map[string]string{"stop_id": "a", "verdict": "nope"}).AssertStatus(422)
	as.PostJSON(path+"/messages", map[string]string{"stop_id": "a", "body": "why?"}).AssertOK().AssertJSONPath("author", "user")
	as.PostJSON(path+"/finish", nil).AssertOK().AssertJSONPath("status", "finished")
	as.GetJSON(path+"/export?with_results=true").AssertOK().AssertJSONPath("name", "stack.tour.json")
	as.GetJSON("/ui/guides").AssertOK().AssertJSONPath("0.decided", 1)
	as.DeleteJSON(path).AssertNoContent()
	as.GetJSON(path).AssertNotFound()
}

func TestGuides_ServerImport_StartsAReview(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	as := c.ActingAs(alice)

	as.PostJSON("/ui/guides", map[string]string{"content": `{"version":1,"title":"Shared","stops":[{"id":"a","title":"A","pr":"acme/api#1"}]}`}).AssertOK()
	as.PostJSON("/ui/guides", map[string]string{"content": `{}`}).AssertStatus(422)
	as.GetJSON("/ui/guides").AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.title", "Shared")
	as.PostJSON("/ui/guides/take-open", nil).AssertOK().AssertJSON("")
}

func TestGuides_ServerGuest_Returns401(t *testing.T) {
	tests.New(t).GetJSON("/ui/guides").AssertUnauthorized()
}
