package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

func createUsersTable(ctx context.Context) error {
	if db.From(ctx).Dialect() == db.MySQL {
		// Compare strings byte for byte, as Postgres and SQLite do; MySQL's default collation would make keys
		// and paths that differ only in case or accents collide. Tables created from here on inherit it.
		if _, err := db.Exec(ctx, "ALTER DATABASE CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin"); err != nil {
			return err
		}
	}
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
