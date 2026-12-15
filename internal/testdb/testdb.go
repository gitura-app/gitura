// Package testdb gives package tests a migrated database on a fresh SQLite file, without importing the routes
// (and so the packages under test) that the feature tests' application brings in. With TEST_DATABASE_URL set to a
// mysql:// server URL, each base path gets a database of its own on that server instead.
package testdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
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
	dbURL := "sqlite:" + filepath.ToSlash(filepath.Join(dir, "test.sqlite"))
	if server := os.Getenv("TEST_DATABASE_URL"); server != "" {
		dbURL = mysqlDatabase(t, server, dir)
	}
	a := open(t, dir, dbURL)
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

func open(t testing.TB, dir, dbURL string) *laravel.App {
	t.Helper()
	a, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV":           "testing",
			"APP_KEY":           "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"APP_BASE_PATH":     dir,
			"DATABASE_URL":      dbURL,
			"OTEL_SDK_DISABLED": "true",
		}),
		Drivers:    []db.Driver{sqlite.Driver, mysql.Driver},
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
	return a
}

// mysqlDatabase creates the database dir names on server, dropped when t ends, and returns its URL. The same
// dir names the same database, so a test that reopens dir sees what it wrote.
func mysqlDatabase(t testing.TB, server, dir string) string {
	t.Helper()
	u, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(dir))
	name := "gitura_test_" + hex.EncodeToString(sum[:8])
	u.Path = ""
	ctx := open(t, dir, u.String()).Context(context.Background())
	if _, err := db.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "DROP DATABASE IF EXISTS "+name); err != nil {
			t.Error(err)
		}
	})
	u.Path = "/" + name
	return u.String()
}
