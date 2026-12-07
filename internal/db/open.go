// Package db provides the SQLite-backed app state store for gitura.
// State stored here is managed by the application and is not intended
// for direct user editing (use internal/settings for user-editable config).
package db

import (
	"database/sql"
	_ "embed" // schema.sql
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3" // SQLite driver
)

// schema is the DDL run on every Open to ensure tables exist.
// It is idempotent — all statements use IF NOT EXISTS.
//
//go:embed schema.sql
var schema string

// addedColumns are columns added to a table after it shipped: CREATE TABLE IF NOT EXISTS leaves an existing
// table without them. Each def is the column's definition as in schema.sql.
var addedColumns = []struct{ table, column, def string }{
	{"grill_session", "touched_at", "TEXT NOT NULL DEFAULT ''"},
}

// Open opens (or creates) the gitura state database at stateDir/gitura/state.db.
// The directory is created with mode 0700 if it does not exist.
// The schema is applied on every open so new tables are created automatically.
func Open(stateDir string) (*sql.DB, error) {
	dir := filepath.Join(stateDir, "gitura")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("db: create state dir: %w", err)
	}

	dbPath := filepath.Join(dir, "state.db")
	// _txlock=immediate: a transaction that reads before it writes would otherwise fail with SQLITE_BUSY
	// on a concurrent write instead of waiting for it.
	sqlDB, err := sql.Open("sqlite3", dbPath+"?_journal=WAL&_fk=on&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}

	if _, err := sqlDB.Exec(schema); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: migrate: %w", err)
	}
	if err := addColumns(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: migrate: %w", err)
	}

	return sqlDB, nil
}

// addColumns adds each of addedColumns its table lacks. The transaction holds the write lock (_txlock=immediate),
// so two windows opening the database at once can't both add a column.
func addColumns(sqlDB *sql.DB) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, c := range addedColumns {
		var n int
		if err := tx.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", c.table, c.column).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := tx.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", c.table, c.column, c.def)); err != nil {
			return fmt.Errorf("add %s.%s: %w", c.table, c.column, err)
		}
	}
	return tx.Commit()
}
