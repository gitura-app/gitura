//go:build !dev

package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestDevLogin_UntaggedBuild_IsNotFound(t *testing.T) {
	tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "local"})).Get("/auth/dev/login").AssertNotFound()
}
