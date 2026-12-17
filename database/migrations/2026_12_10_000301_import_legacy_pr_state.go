package migrations

import (
	"context"

	"go.laravel.com/db"
)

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
