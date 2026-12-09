package migrations_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	legacydb "app/internal/db"
	"app/internal/grill"
	"app/internal/testdb"
)

func TestImportLegacyGrills_StateDBBeside_MovesGrillsToTheLocalUser(t *testing.T) {
	cache := t.TempDir()
	sqlDB, err := legacydb.Open(cache)
	require.NoError(t, err)
	const stamp = "2026-01-02T03:04:05.000Z"
	for _, stmt := range []string{
		`INSERT INTO grill_session (id, topic, doc, project, axes, staged, created_at, updated_at)
			VALUES ('g-1', 'Habits', 'docs/design.md', '/p', '[{"key":"ux","name":"UX"}]', '[]', '` + stamp + `', '` + stamp + `')`,
		`INSERT INTO grill_question (session_id, id, position, spec, status, answer)
			VALUES ('g-1', 'q1', 0, '{"id":"q1","round":1,"title":"Q","level":"check","level_reason":"r","rec":{"why":"w","text":"t"}}', 'answered', '{"kind":"accept"}')`,
		`INSERT INTO grill_event (session_id, thread, kind, data, created_at)
			VALUES ('g-1', 'q1', 'message', '{"author":"user","body":"why?"}', '` + stamp + `')`,
	} {
		_, err := sqlDB.Exec(stmt)
		require.NoError(t, err)
	}
	require.NoError(t, sqlDB.Close())

	ctx, user := testdb.ContextIn(t, filepath.Join(cache, "gitura"))
	g, err := grill.NewStore(user).Get(ctx, "g-1")

	require.NoError(t, err)
	assert.Equal(t, "Habits", g.Topic)
	assert.Equal(t, "UX", g.Axes[0].Name)
	assert.Equal(t, 0, g.Visual.Version)
	assert.Empty(t, g.ListenUntil)
	assert.Equal(t, stamp, g.UpdatedAt)
	require.Len(t, g.Questions, 1)
	assert.Equal(t, "accept", g.Questions[0].Answer.Kind)
	assert.Empty(t, g.Questions[0].Explore)
	require.Len(t, g.Questions[0].Messages, 1)
	assert.Equal(t, "why?", g.Questions[0].Messages[0].Body)
	assert.Equal(t, g.LastSeq, g.Questions[0].Messages[0].Seq)
}
