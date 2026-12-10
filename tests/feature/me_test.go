package feature_test

import (
	"testing"

	"app/tests"
)

func TestMe_Desktop_ReturnsTheLocalUser(t *testing.T) {
	c := tests.NewDesktop(t)

	c.GetJSON("/ui/me").AssertOK().AssertJSONPath("local", true)
	c.GetJSON("/ui/me").AssertOK().AssertJSONPath("id", 1)
	c.AssertDatabaseCount("users", 1)
}

func TestMe_ServerGuest_Returns401(t *testing.T) {
	tests.New(t).GetJSON("/ui/me").AssertUnauthorized()
}
