// Package migrations lists gitura's database migrations, which run on SQLite and Postgres alike.
package migrations

import "go.laravel.com/db"

// All lists every migration in the order it runs.
var All = []db.Migration{
	{Name: "2026_12_09_000000_create_users_table", Run: createUsersTable},
}
