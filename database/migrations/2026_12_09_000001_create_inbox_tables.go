package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createInboxTables(ctx context.Context) error {
	err := schema.Create(ctx, "inbox_items", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("key").Default("")
		table.String("source")
		table.Text("title")
		table.Text("summary").Default("")
		table.Text("body_md").Default("")
		table.JSON("links")
		table.JSON("actions")
		table.Boolean("allow_reply").Default(true)
		table.JSON("reply_command").Nullable()
		table.Boolean("done_on_response").Default(false)
		table.String("status").Default("open")
		table.Timestamps()

		table.Index("user_id", "created_at")
	})
	if err != nil {
		return err
	}
	// A key names one item that is not done; the schema builder has no partial index. MySQL has none either,
	// so it indexes an expression that is NULL for the rows the partial index leaves out.
	liveKey := `CREATE UNIQUE INDEX inbox_items_live_key ON inbox_items (user_id, key) WHERE key <> '' AND status <> 'done'`
	if db.From(ctx).Dialect() == db.MySQL {
		liveKey = "CREATE UNIQUE INDEX inbox_items_live_key ON inbox_items (user_id, (CASE WHEN `key` <> '' AND status <> 'done' THEN `key` END))"
	}
	if _, err := db.Exec(ctx, liveKey); err != nil {
		return err
	}
	return schema.Create(ctx, "inbox_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("item_id")
		table.Foreign("item_id").References("inbox_items", "id").CascadeOnDelete()
		table.String("kind")
		table.JSON("data")
		table.Timestamp("created_at")

		table.Index("user_id", "id")
		table.Index("item_id", "id")
	})
}
