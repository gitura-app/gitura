package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addOriginToInboxItems(ctx context.Context) error {
	return schema.Alter(ctx, "inbox_items", func(table *schema.Blueprint) {
		table.String("repo").Default("")
		table.JSON("session").Nullable()
	})
}
