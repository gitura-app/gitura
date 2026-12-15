package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPushSubscriptionsTable(ctx context.Context) error {
	return schema.Create(ctx, "push_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		// MySQL keys cap at 3072 bytes, 768 utf8mb4 characters.
		table.String("endpoint").Length(700).Unique()
		table.String("p256dh")
		table.String("auth")
		table.Timestamps()

		table.Index("user_id")
	})
}
