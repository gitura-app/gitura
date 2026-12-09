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

func importLegacyInbox(ctx context.Context) error {
	err := legacyRows(ctx, "inbox_item", `SELECT id, key, source, title, summary, body_md, links, actions, allow_reply, reply_command,
		done_on_response, status, created_at, updated_at FROM inbox_item`, func(user int64, c []any) error {
		values := db.Values{
			"id": c[0], "user_id": user, "key": c[1], "source": c[2], "title": c[3], "summary": c[4], "body_md": c[5],
			"links": c[6], "actions": c[7], "allow_reply": c[8], "reply_command": c[9], "done_on_response": c[10],
			"status": c[11], "created_at": legacyTime(c[12]), "updated_at": legacyTime(c[13]),
		}
		if values["reply_command"] == "" {
			values["reply_command"] = nil
		}
		return db.Table("inbox_items").Insert(ctx, values)
	})
	if err != nil {
		return err
	}
	return legacyRows(ctx, "inbox_event", `SELECT seq, item_id, kind, data, created_at FROM inbox_event ORDER BY seq`, func(user int64, c []any) error {
		return db.Table("inbox_events").Insert(ctx, db.Values{
			"id": c[0], "user_id": user, "item_id": c[1], "kind": c[2], "data": c[3], "created_at": legacyTime(c[4]),
		})
	})
}

func importLegacyGuides(ctx context.Context) error {
	err := legacyRows(ctx, "guide_review", `SELECT id, title, intro_md, outro_md, status, agent, imported, created_at, updated_at
		FROM guide_review`, func(user int64, c []any) error {
		return db.Table("guide_reviews").Insert(ctx, db.Values{
			"id": c[0], "user_id": user, "title": c[1], "intro_md": c[2], "outro_md": c[3], "status": c[4], "agent": c[5],
			"imported": c[6], "created_at": legacyTime(c[7]), "updated_at": legacyTime(c[8]),
		})
	})
	if err != nil {
		return err
	}
	err = legacyRows(ctx, "guide_stop", `SELECT review_id, id, position, spec, verdict, comment, reviewed_sha FROM guide_stop`, func(user int64, c []any) error {
		return db.Table("guide_stops").Insert(ctx, db.Values{
			"user_id": user, "review_id": c[0], "stop_id": c[1], "position": c[2], "spec": c[3], "verdict": c[4], "comment": c[5],
			"reviewed_sha": c[6],
		})
	})
	if err != nil {
		return err
	}
	err = legacyRows(ctx, "guide_event", `SELECT seq, review_id, stop_id, kind, data, created_at FROM guide_event ORDER BY seq`, func(user int64, c []any) error {
		return db.Table("guide_events").Insert(ctx, db.Values{
			"id": c[0], "user_id": user, "review_id": c[1], "stop_id": c[2], "kind": c[3], "data": c[4], "created_at": legacyTime(c[5]),
		})
	})
	if err != nil {
		return err
	}
	return legacyRows(ctx, "guide_post", `SELECT review_id, pr, token, state, attempts, url, updated_at FROM guide_post`, func(user int64, c []any) error {
		at := legacyTime(c[6])
		return db.Table("guide_posts").Insert(ctx, db.Values{
			"user_id": user, "review_id": c[0], "pr": c[1], "token": c[2], "state": c[3], "attempts": c[4], "url": c[5],
			"created_at": at, "updated_at": at,
		})
	})
}
