package feature_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/auth/social"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/grill"
	"app/internal/inbox"
	imodel "app/internal/model"
	"app/models"
	"app/services"
	"app/tests"
)

func withEnv(t *testing.T, vars map[string]string) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(vars))
}

func TestThrottle_UIRequests_RefusesPastTheLimitWithAReadableMessage(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_RATE_PER_MINUTE": "2"})
	alice := githubUser(t, c, 1, "alice")
	as := c.ActingAs(alice)

	as.GetJSON("/ui/inbox/count").AssertOK()
	as.GetJSON("/ui/inbox/count").AssertOK()
	as.GetJSON("/ui/inbox/count").AssertTooManyRequests().
		AssertJSONPath("message", "You're sending requests too fast. Try again in 30 seconds.")
	c.ActingAs(githubUser(t, c, 2, "bob")).GetJSON("/ui/inbox/count").AssertOK()
}

func TestThrottle_Writes_HaveTheirOwnStricterLimit(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_STRICT_RATE_PER_MINUTE": "1"})
	as := c.ActingAs(githubUser(t, c, 1, "alice"))

	as.PostJSON("/ui/inbox/items/missing/dismiss", nil).AssertNotFound()
	as.PostJSON("/ui/inbox/items/missing/dismiss", nil).AssertTooManyRequests()
	as.GetJSON("/ui/prs").AssertTooManyRequests()
	as.GetJSON("/ui/inbox/count").AssertOK()
}

func TestThrottle_SignIn_CountsEachIPAddress(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_SIGNIN_RATE_PER_MINUTE": "1", "GITHUB_CLIENT_ID": "Iv1.test", "GITHUB_CLIENT_SECRET": "secret"})
	gh := c.FakeSocial(social.GitHub, octocat("ghu_first"))

	gh.Get("/auth/github/redirect").AssertRedirect("https://social.fake/github/authorize")
	gh.Get("/auth/github/redirect").AssertTooManyRequests()
	gh.WithIP("203.0.113.7").Get("/auth/github/redirect").AssertRedirect("https://social.fake/github/authorize")
}

func TestThrottle_SignInOverIPv6_CountsTheNetwork(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_SIGNIN_RATE_PER_MINUTE": "1"})
	body := map[string]any{"client_name": "Claude Code", "redirect_uris": []string{"http://127.0.0.1:33418/callback"}}

	c.WithIP("2001:db8:0:1::1").PostJSON("/oauth/register", body).AssertCreated()
	c.WithIP("2001:db8:0:1::2").PostJSON("/oauth/register", body).AssertTooManyRequests()
	c.WithIP("2001:db8:0:2::1").PostJSON("/oauth/register", body).AssertCreated()
}

func TestThrottle_TrustedProxy_CountsTheVisitorBehindIt(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_SIGNIN_RATE_PER_MINUTE": "1", "TRUSTED_PROXIES": "192.0.2.51"})
	body := map[string]any{"client_name": "Claude Code", "redirect_uris": []string{"http://127.0.0.1:33418/callback"}}
	from := func(peer, visitor string) *laraveltest.Client {
		return c.WithIP(peer).WithHeader("X-Forwarded-For", visitor)
	}

	from("192.0.2.51", "203.0.113.7").PostJSON("/oauth/register", body).AssertCreated()
	from("192.0.2.51", "203.0.113.7").PostJSON("/oauth/register", body).AssertTooManyRequests()
	from("192.0.2.51", "203.0.113.8").PostJSON("/oauth/register", body).AssertCreated()
	from("198.51.100.1", "203.0.113.9").PostJSON("/oauth/register", body).AssertCreated()
	from("198.51.100.1", "203.0.113.10").PostJSON("/oauth/register", body).AssertTooManyRequests()
}

func TestThrottle_MCPRegistration_CountsEachIPAddress(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_SIGNIN_RATE_PER_MINUTE": "1"})
	body := map[string]any{"client_name": "Claude Code", "redirect_uris": []string{"http://127.0.0.1:33418/callback"}}

	c.PostJSON("/oauth/register", body).AssertCreated()
	c.PostJSON("/oauth/register", body).AssertTooManyRequests()
	c.WithIP("203.0.113.7").PostJSON("/oauth/register", body).AssertCreated()
}

func TestThrottle_Desktop_HasNoLimit(t *testing.T) {
	c := tests.NewDesktop(t, laraveltest.Env(map[string]string{"GITURA_RATE_PER_MINUTE": "1"}))

	c.GetJSON("/ui/me").AssertOK()
	c.GetJSON("/ui/me").AssertOK()
}

func TestQuota_GuidedReviews_RefusesPastTheOpenLimitAndTheTourSize(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_MAX_OPEN_GUIDES": "1", "GITURA_MAX_TOUR_BYTES": "300"})
	as := c.ActingAs(githubUser(t, c, 1, "alice"))
	tour := `{"version":1,"title":"Shared","stops":[{"id":"a","title":"A","pr":"acme/api#1"}]}`

	as.PostJSON("/ui/guides", map[string]string{"content": tour}).AssertOK()
	as.PostJSON("/ui/guides", map[string]string{"content": tour}).AssertStatus(422).
		AssertJSONPath("message", "validation: you have 1 guided reviews that aren't finished, the most you can keep. Finish or delete some first.")

	c.ActingAs(githubUser(t, c, 2, "bob")).PostJSON("/ui/guides", map[string]string{
		"content": `{"version":1,"title":"` + strings.Repeat("x", 290) + `","stops":[{"id":"a","title":"A","pr":"acme/api#1"}]}`,
	}).AssertStatus(422).AssertJSONPath("message", "validation: the tour is 365 bytes, over the limit of 300 bytes")
}

func TestQuota_Inbox_RefusesPastTheOpenLimitAndTheBodySize(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_MAX_OPEN_INBOX_ITEMS": "1", "GITURA_MAX_INBOX_BODY_BYTES": "10"})
	alice := githubUser(t, c, 1, "alice")
	box := inbox.NewStore(alice.ID)
	box.Limits = services.From(c.Context()).Guards.Quotas.Inbox

	_, _, err := box.Post(c.Context(), imodel.InboxPost{Source: "ci", Title: "Deploy", BodyMD: "12345678901"})
	require.EqualError(t, err, "validation: body_md is 11 bytes, over the limit of 10 bytes")
	first, _, err := box.Post(c.Context(), imodel.InboxPost{Source: "ci", Title: "Deploy", Key: "deploy"})
	require.NoError(t, err)
	_, _, err = box.Post(c.Context(), imodel.InboxPost{Source: "ci", Title: "Deploy again", Key: "deploy"})
	require.NoError(t, err, "a repost replaces the open item")
	_, _, err = box.Post(c.Context(), imodel.InboxPost{Source: "ci", Title: "Other"})
	require.ErrorContains(t, err, "validation: you have 1 inbox items that aren't done")

	require.NoError(t, box.Dismiss(c.Context(), first.ID))
	_, _, err = box.Post(c.Context(), imodel.InboxPost{Source: "ci", Title: "Other"})
	require.NoError(t, err, "a done item frees its place")
}

func TestQuota_Grills_RefusesPastTheOpenLimitAndTheVisualSize(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_MAX_OPEN_GRILLS": "1", "GITURA_MAX_VISUAL_BYTES": "20"})
	alice := githubUser(t, c, 1, "alice")
	grills := grill.NewStore(alice.ID)
	grills.Limits = services.From(c.Context()).Guards.Quotas.Grills
	start := grill.Start{Topic: "Habits", Project: t.TempDir()}

	g, err := grills.Create(c.Context(), start)
	require.NoError(t, err)
	_, err = grills.Create(c.Context(), start)
	require.ErrorContains(t, err, "validation: you have 1 design grills that aren't finished")
	require.EqualError(t, grills.SetVisual(c.Context(), g.ID, "diagram", "<p>"+strings.Repeat("x", 20)+"</p>", ""),
		"validation: html is 27 bytes, over the limit of 20 bytes")
}

func TestQuota_Desktop_HasNoLimit(t *testing.T) {
	assert.Zero(t, services.From(tests.NewDesktop(t).Context()).Guards)
}

func TestWaitlist_CapReached_WaitlistsNewUsersUntilAdmitted(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_MAX_USERS": "1", "GITHUB_CLIENT_ID": "Iv1.test", "GITHUB_CLIENT_SECRET": "secret"})
	alice := octocat("ghu_alice")
	bob := octocat("ghu_bob")
	bob.ID, bob.Nickname = "42", "bob"

	c.FakeSocial(social.GitHub, alice).Get("/auth/github/callback").AssertRedirect("/")
	c.PostJSON("/ui/auth/logout", nil).AssertNoContent()
	c.FakeSocial(social.GitHub, bob).Get("/auth/github/callback").AssertRedirect("/?waitlisted")
	c.GetJSON("/ui/me").AssertUnauthorized()
	tok, err := models.GitHubToken(c.Context(), userID(t, c, 42))
	require.NoError(t, err)
	assert.Nil(t, tok, "a waitlisted user's token is not kept")

	c.FakeSocial(social.GitHub, alice).Get("/auth/github/callback").AssertRedirect("/")
	c.GetJSON("/ui/me").AssertOK().AssertJSONPath("login", "octocat")
	c.PostJSON("/ui/auth/logout", nil).AssertNoContent()

	c.Command("users:admit 5").AssertSuccessful().AssertErrorOutputContains("Admitted 1 users.")
	c.FakeSocial(social.GitHub, bob).Get("/auth/github/callback").AssertRedirect("/")
	c.GetJSON("/ui/me").AssertOK().AssertJSONPath("login", "bob")
}

func TestAdmitUsers_SomeWaiting_AdmitsTheOldestFirst(t *testing.T) {
	c := tests.New(t)
	now := date.Now(c.Context())
	for i, login := range []string{"newer", "oldest", "older"} {
		id := int64(i + 1)
		at := now.Add(-time.Duration([]int{1, 3, 2}[i]) * time.Hour)
		require.NoError(t, model.Create(c.Context(), &models.User{GitHubID: &id, Login: login, WaitlistedAt: &at}))
	}

	c.Command("users:admit 2").AssertSuccessful()

	c.AssertDatabaseHas("users", db.Values{"login": "oldest", "waitlisted_at": nil})
	c.AssertDatabaseHas("users", db.Values{"login": "older", "waitlisted_at": nil})
	c.AssertDatabaseMissing("users", db.Values{"login": "newer", "waitlisted_at": nil})
	c.Command("users:admit none").AssertFailed()
}

func TestSeenAt_Requests_UpdateLastSeenAtAtMostHourly(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	seen := func() time.Time {
		u, err := model.Find[models.User](c.Context(), alice.ID)
		require.NoError(t, err)
		require.NotNil(t, u.LastSeenAt)
		return *u.LastSeenAt
	}

	c.ActingAs(alice).GetJSON("/ui/me").AssertOK()
	first := seen()
	alice.LastSeenAt = &first
	c.Travel(30 * time.Minute).ActingAs(alice).GetJSON("/ui/me").AssertOK()
	assert.Equal(t, first, seen())
	c.Travel(2 * time.Hour).ActingAs(alice).GetJSON("/ui/me").AssertOK()
	assert.True(t, seen().After(first))
}

func TestPruneIdleUsers_IdleAccounts_AreDeletedWithTheirData(t *testing.T) {
	c := withEnv(t, map[string]string{"GITURA_IDLE_DAYS": "30"})
	now := date.Now(c.Context())
	user := func(id int64, login string, seen time.Time, waitlisted bool) *models.User {
		u := models.User{GitHubID: &id, Login: login, LastSeenAt: &seen}
		if waitlisted {
			u.WaitlistedAt = &seen
		}
		require.NoError(t, model.Create(c.Context(), &u))
		return &u
	}
	idle := user(1, "idle", now.AddDate(0, 0, -31), false)
	user(2, "recent", now.AddDate(0, 0, -29), false)
	user(3, "waiting", now.AddDate(0, 0, -90), true)
	_, err := models.LocalUser(c.Context())
	require.NoError(t, err)
	postItem(t, c, idle.ID)

	c.Command("users:prune-idle").AssertSuccessful().AssertErrorOutputContains("Deleted 1 idle accounts.")

	c.AssertDatabaseMissing("users", db.Values{"login": "idle"})
	c.AssertDatabaseCount("users", 3)
	c.AssertDatabaseCount("inbox_items", 0)
}

// userTables returns every table with a user_id column, and whether its user_id cascades from users.
func userTables(t *testing.T, c *laraveltest.Client) map[string]bool {
	t.Helper()
	if db.From(c.Context()).Dialect() == db.MySQL {
		return mysqlUserTables(t, c)
	}
	names, err := db.Select[string](c.Context(), "select name from sqlite_master where type = 'table' and name not like 'sqlite_%'")
	require.NoError(t, err)
	out := map[string]bool{}
	for _, name := range names {
		cols, err := db.Select[string](c.Context(), "select name from pragma_table_info(?)", name)
		require.NoError(t, err)
		if !slices.Contains(cols, "user_id") {
			continue
		}
		cascades, err := db.SelectOne[int](c.Context(),
			"select count(*) from pragma_foreign_key_list(?) where \"from\" = 'user_id' and \"table\" = 'users' and on_delete = 'CASCADE'", name)
		require.NoError(t, err)
		out[name] = cascades == 1
	}
	return out
}

func mysqlUserTables(t *testing.T, c *laraveltest.Client) map[string]bool {
	t.Helper()
	names, err := db.Select[string](c.Context(),
		"select table_name from information_schema.columns where table_schema = database() and column_name = 'user_id'")
	require.NoError(t, err)
	out := map[string]bool{}
	for _, name := range names {
		cascades, err := db.SelectOne[int](c.Context(), `select count(*) from information_schema.referential_constraints rc
			join information_schema.key_column_usage k on k.constraint_schema = rc.constraint_schema and k.constraint_name = rc.constraint_name
			where rc.constraint_schema = database() and rc.table_name = ? and rc.referenced_table_name = 'users'
			and k.column_name = 'user_id' and rc.delete_rule = 'CASCADE'`, name)
		require.NoError(t, err)
		out[name] = cascades == 1
	}
	return out
}

func countFor(t *testing.T, c *laraveltest.Client, table string, user int64) int {
	t.Helper()
	n, err := db.Table(table).WhereEq("user_id", user).Count(c.Context())
	require.NoError(t, err)
	return n
}

// fakeGitHub records the token revocations GitHub receives.
type fakeGitHub struct {
	path, user, pass, token string
}

func (f *fakeGitHub) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		var in struct {
			AccessToken string `json:"access_token"`
		}
		assert.NoError(t, json.Unmarshal(body, &in))
		f.path, f.token = r.Method+" "+r.URL.Path, in.AccessToken
		var ok bool
		f.user, f.pass, ok = r.BasicAuth()
		assert.True(t, ok, "basic auth")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDeleteAccount_Server_RevokesTheTokenAndDeletesOnlyTheUsersRows(t *testing.T) {
	gh := &fakeGitHub{}
	srv := gh.serve(t)
	c := withEnv(t, map[string]string{"GITHUB_CLIENT_ID": "Iv1.test", "GITHUB_CLIENT_SECRET": "secret", "GITHUB_URL": srv.URL})
	c.FakeSocial(social.GitHub, octocat("ghu_alice")).Get("/auth/github/callback").AssertRedirect("/")
	alice, err := model.Query[models.User]().WhereEq("login", "octocat").First(c.Context())
	require.NoError(t, err)
	bob := githubUser(t, c, 2, "bob")
	for _, u := range []int64{alice.ID, bob.ID} {
		postItem(t, c, u)
		createGuide(t, c, u)
		startGrill(t, c, u)
		subscribe(t, c, u, fmt.Sprintf("https://push.example/send/%d", u))
		require.NoError(t, models.UpdatePreferences(c.Context(), u, func(p *models.Preferences) { p.Toggles = map[string]bool{"x": true} }))
	}
	workspaces := services.From(c.Context()).Workspaces
	before := workspaces.For(&alice)
	tables := userTables(t, c)
	bobRows := map[string]int{}
	for table, cascades := range tables {
		assert.True(t, cascades || table == "sessions", "%s.user_id must cascade from users", table)
		bobRows[table] = countFor(t, c, table, bob.ID)
	}

	c.DeleteJSON("/ui/account").AssertNoContent()

	assert.Equal(t, fakeGitHub{path: "DELETE /api/v3/applications/Iv1.test/token", user: "Iv1.test", pass: "secret", token: "ghu_alice"}, *gh)
	c.GetJSON("/ui/me").AssertUnauthorized()
	c.AssertDatabaseMissing("users", db.Values{"id": alice.ID})
	for table := range tables {
		assert.Zero(t, countFor(t, c, table, alice.ID), "alice's rows in %s", table)
		assert.Equal(t, bobRows[table], countFor(t, c, table, bob.ID), "bob's rows in %s", table)
	}
	assert.NotSame(t, before, workspaces.For(&alice), "the deleted user's App is dropped")
}

func TestDeleteAccount_Desktop_IsNotRouted(t *testing.T) {
	tests.NewDesktop(t).DeleteJSON("/ui/account").AssertNotFound()
}
