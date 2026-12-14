package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addScopeToOAuthTables(ctx context.Context) error {
	for _, name := range []string{"oauth_codes", "oauth_tokens"} {
		err := schema.Alter(ctx, name, func(table *schema.Blueprint) {
			table.String("scope").Default("mcp")
		})
		if err != nil {
			return err
		}
	}
	return nil
}
