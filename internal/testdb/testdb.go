// Package testdb gives package tests a migrated database on a fresh SQLite file, without importing the routes
// (and so the packages under test) that the feature tests' application brings in.
package testdb

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"app/database/migrations"
	"app/models"
)

// Context returns a context carrying an application on a migrated database of its own, and the ID of a
// user to own rows. The application closes when t ends.
func Context(t testing.TB) (context.Context, int64) {
	t.Helper()
	return ContextIn(t, t.TempDir())
}

// ContextIn is Context with the application's base path, and so its database, in dir.
func ContextIn(t testing.TB, dir string) (context.Context, int64) {
	t.Helper()
	a, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":           "testing",
			"APP_KEY":           "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"APP_BASE_PATH":     dir,
			"DATABASE_URL":      "sqlite:" + filepath.ToSlash(filepath.Join(dir, "test.sqlite")),
			"OTEL_SDK_DISABLED": "true",
		}),
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := a.Context(context.Background())
	if err := a.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force"); err != nil {
		t.Fatal(err)
	}
	u, err := models.LocalUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, u.ID
}
