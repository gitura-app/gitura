package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addSettledToGrillSessions(ctx context.Context) error {
	return schema.Alter(ctx, "grill_sessions", func(table *schema.Blueprint) {
		table.Boolean("settled").Default(false)
	})
}
