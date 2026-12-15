package feature_test

import (
	"testing"

	"app/internal/model"
	"app/tests"
)

func TestPreferences_Server_AreKeptPerUser(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	appearance := model.AppearanceDTO{TextFont: "inter", CodeFont: "system", TextSize: "large", Theme: "dark", Effects: "on"}

	c.ActingAs(alice).PostJSON("/ui/preferences/ignored-commenters", map[string]string{"login": "renovate"}).AssertNoContent()
	c.ActingAs(alice).PutJSON("/ui/preferences/keybindings", map[string]string{"nextFile": "j"}).AssertNoContent()
	c.ActingAs(alice).PutJSON("/ui/preferences/toggles", map[string]bool{"wrap_lines": false}).AssertNoContent()
	c.ActingAs(alice).PutJSON("/ui/preferences/appearance", appearance).AssertNoContent()

	c.ActingAs(alice).GetJSON("/ui/preferences/ignored-commenters").AssertOK().AssertJSONPath("0.login", "renovate")
	c.ActingAs(alice).GetJSON("/ui/preferences/keybindings").AssertOK().AssertJSONPath("nextFile", "j")
	c.ActingAs(alice).GetJSON("/ui/preferences/toggles").AssertOK().AssertJSONPath("wrap_lines", false)
	c.ActingAs(alice).GetJSON("/ui/preferences/appearance").AssertOK().AssertJSONPath("theme", "dark")

	c.ActingAs(bob).GetJSON("/ui/preferences/ignored-commenters").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(bob).GetJSON("/ui/preferences/appearance").AssertOK().AssertJSONPath("theme", "")

	c.ActingAs(alice).DeleteJSON("/ui/preferences/ignored-commenters/renovate").AssertNoContent()
	c.ActingAs(alice).GetJSON("/ui/preferences/ignored-commenters").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(alice).GetJSON("/ui/preferences/keybindings").AssertOK().AssertJSONPath("nextFile", "j")
}

func TestPreferences_ServerEmptyLogin_Returns422(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")

	c.ActingAs(alice).PostJSON("/ui/preferences/ignored-commenters", map[string]string{"login": " "}).AssertStatus(422)
}

func TestPreferences_ServerGuest_Returns401(t *testing.T) {
	tests.New(t).GetJSON("/ui/preferences/toggles").AssertUnauthorized()
}

func TestIgnoredPRs_Server_AddRemoveKeptPerUser(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")

	c.ActingAs(alice).PostJSON("/ui/preferences/ignored-prs", map[string]string{"entry": "acme/app"}).AssertOK()
	c.ActingAs(alice).PostJSON("/ui/preferences/ignored-prs", map[string]string{"entry": "acme/web#3"}).AssertOK().AssertJSONCount("", 2)
	c.ActingAs(alice).PostJSON("/ui/preferences/ignored-prs", map[string]string{"entry": "acme/app/x"}).AssertStatus(422)
	c.ActingAs(bob).GetJSON("/ui/preferences/ignored-prs").AssertOK().AssertJSONCount("", 0)

	c.ActingAs(alice).DeleteJSON("/ui/preferences/ignored-prs?entry=acme%2Fweb%233").AssertOK().AssertJSONCount("", 1)
	c.ActingAs(alice).GetJSON("/ui/preferences/ignored-prs").AssertOK().AssertJSONPath("0", "acme/app")
}
