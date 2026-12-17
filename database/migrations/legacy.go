package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

// legacyLayout is how the pre-Laravel state database wrote its times.
const legacyLayout = "2006-01-02T15:04:05.000Z"

// legacyRows calls row for each row query returns from the desktop's pre-Laravel state database (state.db
// beside the new one), with that row's columns and the local user's ID. It does nothing where there is no
// state.db, such as on the server build, or when state.db predates table.
func legacyRows(ctx context.Context, table, query string, row func(user int64, cols []any) error) error {
	path := filepath.Join(config.From(ctx).App.BasePath, "state.db")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	legacy, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer func() { _ = legacy.Close() }()
	var n int
	if err := legacy.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil || n == 0 {
		return err
	}
	rows, err := legacy.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	defer func() { _ = rows.Close() }()
	user, err := localUserID(ctx)
	if err != nil {
		return err
	}
	return eachRow(rows, func(cols []any) error { return row(user, cols) })
}

// localUserID returns the local user's ID, creating the user first if need be. It reads no more of users than
// this migration's time had, since the User model gains the columns of later migrations.
func localUserID(ctx context.Context) (int64, error) {
	id, err := db.SelectOne[int64](ctx, `SELECT id FROM users WHERE local = ? LIMIT 1`, true)
	if !db.IsNotFound(err) {
		return id, err
	}
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, `INSERT INTO users (local, created_at, updated_at) VALUES (?, ?, ?)`, true, now, now); err != nil {
		return 0, err
	}
	return db.SelectOne[int64](ctx, `SELECT id FROM users WHERE local = ? LIMIT 1`, true)
}

// eachRow calls row with the columns of each of rows.
func eachRow(rows *sql.Rows, row func(cols []any) error) error {
	types, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	for rows.Next() {
		cols := make([]any, len(types))
		ptrs := make([]any, len(types))
		for i := range cols {
			ptrs[i] = &cols[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if err := row(cols); err != nil {
			return err
		}
	}
	return rows.Err()
}

// legacyTime parses a time the pre-Laravel state database wrote; one it left empty or malformed reads as now.
func legacyTime(v any) time.Time {
	if s, ok := v.(string); ok {
		if t, err := time.Parse(legacyLayout, s); err == nil {
			return t
		}
	}
	return time.Now().UTC()
}
