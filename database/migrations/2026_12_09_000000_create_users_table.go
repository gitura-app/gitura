package migrations

import (
	"context"

	"go.laravel.com/schema"
	"go.laravel.com/session"
)

func createUsersTable(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("local").Default(false)
		table.BigInteger("github_id").Nullable().Unique()
		table.String("login").Default("")
		table.String("name").Default("")
		table.String("avatar_url").Default("")
		table.Text("github_token").Nullable()
		table.RememberToken()
		table.Timestamp("last_seen_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	return session.CreateTable(ctx)
}
