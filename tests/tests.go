// Package tests builds gitura's Laravel application for feature tests, each on a fresh in-memory SQLite database.
package tests

import (
	"context"
	"os"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/internal/app"
	"app/services"
)

var testEnv = map[string]string{
	"APP_ENV":           "testing",
	"APP_DEBUG":         "true",
	"APP_KEY":           "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	"DATABASE_URL":      "sqlite::memory:",
	"CACHE_STORE":       "memory",
	"QUEUE_CONNECTION":  "sync",
	"SESSION_DRIVER":    "memory",
	"OTEL_SDK_DISABLED": "true",
}

// spa stands in for the built frontend the server build serves; with it, routes.Web registers the server
// build's routes, without the desktop-only ones.
var spa = fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>gitura</title>")}}

// landing stands in for the landing page the server build shows guests.
var landing = []byte(`<html lang="en"><img src="media/brand/gitura-mark.svg">`)

// New builds the server build's application, on TEST_DATABASE_URL's server when it is set.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	if server := os.Getenv("TEST_DATABASE_URL"); server != "" {
		with = append(with, laraveltest.Env(map[string]string{"DATABASE_URL": server}))
	}
	return build(t, bootstrap.Options(spa, landing), with)
}

// NewDesktop builds the desktop window's application.
func NewDesktop(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	return build(t, bootstrap.Desktop(testEnv, nil), with)
}

// NewDesktopWindow builds the desktop window's application and starts the App behind the window, on settings of its own.
func NewDesktopWindow(t testing.TB) (*laraveltest.Client, *app.App) {
	// os.UserConfigDir reads HOME on macOS and AppData on Windows.
	dir := t.TempDir()
	for _, name := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(name, dir)
	}
	window := app.New("")
	window.Emit = func(string, any) {}
	var web *laravel.App
	options := bootstrap.Desktop(testEnv, window)
	options.Services = laravel.BuildServices(func(env *config.Env, la *laravel.App) services.Services {
		web = la
		return services.Desktop(window)(env, la)
	})
	c := build(t, options, nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	app.StartEmbedded(ctx, window, web)
	return c, window
}

func build(t testing.TB, options laravel.Options, with []laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{laraveltest.Env(testEnv), laraveltest.RefreshDatabase}, with...)
	return laraveltest.New(t, options, with...)
}
