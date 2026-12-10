package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createOAuthTables(ctx context.Context) error {
	err := schema.Create(ctx, "oauth_clients", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.String("name")
		table.JSON("redirect_uris")
		table.Timestamps()
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "oauth_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("client_id")
		table.Foreign("client_id").References("oauth_clients", "id").CascadeOnDelete()
		table.String("access_hash").Unique()
		table.Timestamp("access_expires_at")
		table.String("refresh_hash").Unique()
		table.Timestamp("refresh_expires_at")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "oauth_codes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("client_id")
		table.Foreign("client_id").References("oauth_clients", "id").CascadeOnDelete()
		table.String("code_hash").Unique()
		table.Text("redirect_uri")
		table.String("challenge")
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.ForeignID("token_id").Nullable().References("oauth_tokens").NullOnDelete()
		table.Timestamps()
	})
}
