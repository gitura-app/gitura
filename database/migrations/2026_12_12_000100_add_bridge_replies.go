package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addBridgeReplies(ctx context.Context) error {
	err := schema.Alter(ctx, "inbox_items", func(table *schema.Blueprint) {
		table.String("reply_client").Default("")
		table.String("reply_host").Default("")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "inbox_replies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("item_id")
		table.Foreign("item_id").References("inbox_items", "id").CascadeOnDelete()
		table.String("client_id")
		table.Text("message")
		table.Timestamp("started_at").Nullable()
		table.Boolean("stopping").Default(false)
		table.Timestamp("created_at")

		table.Index("user_id", "client_id", "id")
	})
}
