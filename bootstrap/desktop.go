package bootstrap

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/crypt"

	"app/internal/app"
	"app/internal/keyring"
)

// NewDesktop builds the application on the database in the user's cache directory, and migrates it; window is
// the App whose frontend it serves, nil for the window-less commands. Its APP_KEY lives in the system keyring,
// never beside the data it decrypts.
func NewDesktop(ctx context.Context, window *app.App) (*laravel.App, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("desktop: resolve the cache dir: %w", err)
	}
	base := filepath.Join(cacheDir, "gitura")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, fmt.Errorf("desktop: create %s: %w", base, err)
	}
	key, err := keyring.AppKey(func() string { return crypt.GenerateKey(crypt.AES256CBC) })
	if err != nil {
		return nil, err
	}
	a, err := laravel.New(Desktop(map[string]string{
		"APP_NAME":          "gitura",
		"APP_KEY":           key,
		"APP_BASE_PATH":     base,
		"DATABASE_URL":      "sqlite:app.sqlite", // relative to APP_BASE_PATH
		"CACHE_STORE":       "memory",
		"QUEUE_CONNECTION":  "sync",
		"SESSION_DRIVER":    "memory",
		"LOG_LEVEL":         "warning",
		"OTEL_SDK_DISABLED": "true",
	}, window))
	if err != nil {
		return nil, fmt.Errorf("desktop: %w", err)
	}
	if err := a.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force"); err != nil {
		_ = a.Close()
		return nil, fmt.Errorf("desktop: migrate: %w", err)
	}
	return a, nil
}
