package feature_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.laravel.com/laraveltest"

	"app/internal/grill"
	imodel "app/internal/model"
	"app/tests"
)

func startGrill(t *testing.T, c *laraveltest.Client, user int64) imodel.GrillSession {
	t.Helper()
	g, err := grill.NewStore(user).Create(c.Context(), grill.Start{
		Topic: "Habits", Project: t.TempDir(), Questions: []imodel.GrillQuestionSpec{{
			ID: "q1", Round: 1, Title: "Store?", Level: "skim", LevelReason: "low stakes", Rec: imodel.GrillRecommendation{Text: "SQLite", Why: "Simple."},
		}},
	})
	require.NoError(t, err)
	return g
}

func TestGrill_Server_UsersReachOnlyTheirOwnGrills(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	g := startGrill(t, c, alice.ID)
	url := "/ui/grills/" + g.ID
	accept := imodel.GrillAction{Type: grill.ActionAnswer, QuestionID: "q1", Answer: &imodel.GrillAnswer{Kind: "accept"}}

	c.ActingAs(alice).GetJSON("/ui/grills").AssertOK().AssertJSONCount("", 1)
	c.ActingAs(bob).GetJSON("/ui/grills").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(bob).GetJSON(url).AssertNotFound().AssertJSONPath("message", grill.ErrNotFound.Error())
	c.ActingAs(bob).PostJSON(url+"/staged", accept).AssertNotFound()
	c.ActingAs(bob).PostJSON(url+"/questions/q1/ask", map[string]string{"text": "why?"}).AssertNotFound()
	c.ActingAs(bob).PostJSON(url+"/visualize", nil).AssertNotFound()
	c.ActingAs(bob).PutJSON(url+"/subagent", map[string]bool{"on": false}).AssertNotFound()
	c.ActingAs(bob).DeleteJSON(url, nil).AssertNoContent()

	c.ActingAs(alice).GetJSON(url).AssertOK().AssertJSONPath("use_subagent", true).AssertJSONPath("pending", []any{})
}

func TestGrill_ServerStageAndSend_ReachesTheAgent(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	g := startGrill(t, c, alice.ID)
	url := "/ui/grills/" + g.ID

	c.ActingAs(alice).PostJSON(url+"/staged", imodel.GrillAction{Type: grill.ActionAnswer, QuestionID: "q1", Answer: &imodel.GrillAnswer{Kind: "accept"}}).
		AssertNoContent()
	c.ActingAs(alice).PostJSON(url+"/staged", imodel.GrillAction{Type: grill.ActionExplore, QuestionID: "q1"}).AssertStatus(422)
	c.ActingAs(alice).PostJSON(url+"/send", map[string]bool{"finish": false}).AssertNoContent()
	c.ActingAs(alice).GetJSON(url).AssertOK().
		AssertJSONPath("working", true).
		AssertJSONPath("questions.0.status", "answered").
		AssertJSONPath("questions.0.title", "Store?")
	c.ActingAs(alice).DeleteJSON(url, nil).AssertNoContent()
	c.ActingAs(alice).GetJSON("/ui/grills").AssertOK().AssertJSONCount("", 0)
}

func TestGrillDoc_Server_IsNotRouted(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	g := startGrill(t, c, alice.ID)
	// The doc exists, so only the route's absence can answer 404.
	doc := filepath.Join(g.Project, filepath.FromSlash(g.Doc))
	require.NoError(t, os.MkdirAll(filepath.Dir(doc), 0o700))
	require.NoError(t, os.WriteFile(doc, []byte("# Design"), 0o600))

	c.ActingAs(alice).GetJSON("/ui/grills/" + g.ID + "/doc").AssertNotFound()
}
