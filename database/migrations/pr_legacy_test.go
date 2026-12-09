package migrations_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/model"

	legacydb "app/internal/db"
	"app/internal/testdb"
	"app/models"
)

func TestImportLegacyPRState_StateDBBeside_MovesRowsToTheLocalUser(t *testing.T) {
	cache := t.TempDir()
	sqlDB, err := legacydb.Open(cache)
	require.NoError(t, err)
	_, err = sqlDB.Exec(`INSERT INTO pr_state (owner, repo, number, local_path) VALUES ('o', 'r', 1, '/src/r'), ('o', 'r', 2, '')`)
	require.NoError(t, err)
	_, err = sqlDB.Exec(`INSERT INTO submodule_file_viewed (owner, repo, number, submodule, path, pointer, fingerprint) VALUES ('o', 'r', 1, 'lib', 'lib', 1, 'fp')`)
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	ctx, user := testdb.ContextIn(t, filepath.Join(cache, "gitura"))
	states, err := model.Query[models.PRState]().WhereEq("user_id", user).OrderBy("number").Get(ctx)
	require.NoError(t, err)
	marks, err := model.Query[models.ViewedSubmoduleFile]().WhereEq("user_id", user).Get(ctx)
	require.NoError(t, err)

	require.Len(t, states, 2)
	assert.Equal(t, "/src/r", states[0].LocalPath)
	assert.Empty(t, states[1].LocalPath)
	require.Len(t, marks, 1)
	assert.True(t, marks[0].Pointer)
	assert.Equal(t, "fp", marks[0].Fingerprint)
}
