package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addWaitlistedAtToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("waitlisted_at").Nullable()
	})
}
