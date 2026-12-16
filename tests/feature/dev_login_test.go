//go:build dev

package feature_test

import (
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestDevLogin_Local_SignsInAnAdmittedUser(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "local", "GITURA_MAX_USERS": "1", "GITHUB_CLIENT_ID": "Iv1.test", "GITHUB_CLIENT_SECRET": "secret",
	}))
	c.FakeSocial(social.GitHub, octocat("ghu_first")).Get("/auth/github/callback").AssertRedirect("/")

	c.Get("/auth/dev/login").AssertRedirect("/")
	c.Get("/auth/dev/login").AssertRedirect("/")

	c.GetJSON("/ui/me").AssertOK().AssertJSONPath("login", "dev")
	c.GetJSON("/ui/auth/state").AssertOK().AssertJSONPath("is_authenticated", true)
	c.AssertDatabaseHas("users", db.Values{"login": "dev", "waitlisted_at": nil})
	c.AssertDatabaseCount("users", 2)
}

func TestDevLogin_NotLocal_IsNotFound(t *testing.T) {
	tests.New(t).Get("/auth/dev/login").AssertNotFound()
}
