package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/grill"
	"app/internal/model"
	"app/internal/testdb"
)

func TestGrillDoc_WrittenDoc_ReturnsMarkdown(t *testing.T) {
	ctx, user := testdb.Context(t)
	a := New("")
	a.ctx = ctx
	a.openGrills(user)
	rated := map[string]string{"ux": "good", "correct": "good", "risk": "good", "cost": "na"}
	g, err := a.grills.Create(ctx, grill.Start{
		Topic: "Hub", Intent: "Share one gitura.", Project: t.TempDir(),
		Questions: []model.GrillQuestionSpec{{
			ID: "q1", Round: 1, Title: "Where?", Body: "Context.", Level: "check", LevelReason: "clear answer",
			Options: []model.GrillOption{{Key: "A", Text: "Here", Ratings: rated}, {Key: "B", Text: "There", Ratings: rated}},
			Rec:     model.GrillRecommendation{Option: "A", Why: "Because."},
		}},
	})
	require.NoError(t, err)

	_, err = a.GrillDoc(g.ID)
	assert.ErrorContains(t, err, "notfound:")

	path, err := a.grills.DocPath(ctx, g.ID)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("# Hub\n"), 0o600))
	doc, err := a.GrillDoc(g.ID)
	require.NoError(t, err)
	assert.Equal(t, "# Hub\n", doc)
}
