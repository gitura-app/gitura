package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPRTables(ctx context.Context) error {
	err := schema.Create(ctx, "pr_states", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("owner")
		table.String("repo")
		table.Integer("number")
		table.Text("local_path").Default("")
		table.Timestamps()

		table.Unique("user_id", "owner", "repo", "number")
	})
	if err != nil {
		return err
	}
	mysql := db.From(ctx).Dialect() == db.MySQL
	err = schema.Create(ctx, "viewed_submodule_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("owner")
		table.String("repo")
		table.Integer("number")
		table.String("submodule")
		table.Text("path")
		table.Boolean("pointer").Default(false)
		table.String("fingerprint")
		table.Timestamps()

		if !mysql {
			table.Unique("user_id", "owner", "repo", "number", "submodule", "path", "pointer")
		}
	})
	if err != nil || !mysql {
		return err
	}
	// MySQL can't put a TEXT column in a key, and the strings alone exceed its 3072-byte key limit.
	_, err = db.Exec(ctx, "CREATE UNIQUE INDEX viewed_submodule_files_unique ON viewed_submodule_files "+
		"(user_id, number, pointer, (CAST(SHA2(CONCAT_WS(CHAR(0), owner, repo, submodule, path), 256) AS CHAR(64))))")
	return err
}

func importLegacyPRState(ctx context.Context) error {
	now := legacyTime(nil)
	err := legacyRows(ctx, "pr_state", `SELECT owner, repo, number, local_path FROM pr_state ORDER BY rowid`, func(user int64, c []any) error {
		return db.Table("pr_states").Insert(ctx, db.Values{
			"user_id": user, "owner": c[0], "repo": c[1], "number": c[2], "local_path": c[3], "created_at": now, "updated_at": now,
		})
	})
	if err != nil {
		return err
	}
	return legacyRows(ctx, "submodule_file_viewed", `SELECT owner, repo, number, submodule, path, pointer, fingerprint FROM submodule_file_viewed`,
		func(user int64, c []any) error {
			return db.Table("viewed_submodule_files").Insert(ctx, db.Values{
				"user_id": user, "owner": c[0], "repo": c[1], "number": c[2], "submodule": c[3], "path": c[4], "pointer": c[5],
				"fingerprint": c[6], "created_at": now, "updated_at": now,
			})
		})
}
