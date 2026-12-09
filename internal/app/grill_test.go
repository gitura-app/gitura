package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitura/internal/grill"
	"gitura/internal/model"
)

func TestGrillDoc_WrittenDoc_ReturnsMarkdown(t *testing.T) {
	a, sqlDB := newTestAppWithStateDB(t, t.TempDir())
	t.Cleanup(func() { _ = sqlDB.Close() })
	a.grills = grill.NewStore(sqlDB)
	rated := map[string]string{"ux": "good", "correct": "good", "risk": "good", "cost": "na"}
	g, err := a.grills.Create(context.Background(), grill.Start{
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

	path, err := a.grills.DocPath(context.Background(), g.ID)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte("# Hub\n"), 0o600))
	doc, err := a.GrillDoc(g.ID)
	require.NoError(t, err)
	assert.Equal(t, "# Hub\n", doc)
}
