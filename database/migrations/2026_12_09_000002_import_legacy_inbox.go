package migrations

import (
	"context"

	"go.laravel.com/db"
)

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
