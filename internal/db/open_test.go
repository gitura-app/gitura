package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_TableFromBeforeAColumn_AddsItOnce(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "gitura"), 0o700))
	old, err := sql.Open("sqlite3", filepath.Join(dir, "gitura", "state.db"))
	require.NoError(t, err)
	_, err = old.Exec(`CREATE TABLE grill_session (id TEXT NOT NULL PRIMARY KEY, topic TEXT NOT NULL, intent TEXT NOT NULL DEFAULT '',
		doc TEXT NOT NULL, project TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', note TEXT NOT NULL DEFAULT '',
		use_subagent BOOLEAN NOT NULL DEFAULT 1, axes TEXT NOT NULL DEFAULT '[]', terms TEXT NOT NULL DEFAULT '[]',
		staged TEXT NOT NULL DEFAULT '[]', visual TEXT NOT NULL DEFAULT '', visual_html TEXT NOT NULL DEFAULT '',
		handled_seq INTEGER NOT NULL DEFAULT 0, listen_until TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL)`)
	require.NoError(t, err)
	require.NoError(t, old.Close())

	for range 2 {
		sqlDB, err := Open(dir)
		require.NoError(t, err)
		var n int
		require.NoError(t, sqlDB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('grill_session') WHERE name = 'touched_at'").Scan(&n))
		assert.Equal(t, 1, n)
		require.NoError(t, sqlDB.Close())
	}
}
