package feature_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gokeyring "github.com/zalando/go-keyring"
	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func newSignIn(t *testing.T) *laraveltest.Client {
	t.Helper()
	return tests.New(t, laraveltest.Env(map[string]string{"GITHUB_CLIENT_ID": "Iv1.test", "GITHUB_CLIENT_SECRET": "secret"}))
}

func octocat(access string) *social.Profile {
	return &social.Profile{
		ID: "583231", Nickname: "octocat", Name: "The Octocat", Avatar: "https://avatars.example/octocat",
		Token: social.Token{Access: access, Refresh: "ghr_refresh", ExpiresAt: time.Now().Add(8 * time.Hour)},
	}
}

func TestSignIn_Redirect_AsksForTheRepoScope(t *testing.T) {
	res := newSignIn(t).Get("/auth/github/redirect")

	res.AssertStatus(302)
	loc, err := url.Parse(res.Header.Get("Location"))
	require.NoError(t, err)
	assert.Contains(t, strings.Fields(loc.Query().Get("scope")), "repo")
}

func TestSignIn_GitHub_CreatesThenReusesTheUserByGitHubID(t *testing.T) {
	c := newSignIn(t)

	c.FakeSocial(social.GitHub, octocat("ghu_first")).Get("/auth/github/redirect").
		AssertRedirect("https://social.fake/github/authorize")
	c.FakeSocial(social.GitHub, octocat("ghu_first")).Get("/auth/github/callback").AssertRedirect("/")
	c.GetJSON("/ui/me").AssertOK().AssertJSONPath("login", "octocat").AssertJSONPath("github_id", 583231)

	renamed := octocat("ghu_second")
	renamed.Nickname = "octocat-renamed"
	c.FakeSocial(social.GitHub, renamed).Get("/auth/github/callback").AssertRedirect("/")

	c.AssertDatabaseCount("users", 1)
	c.AssertDatabaseHas("users", db.Values{"github_id": 583231, "login": "octocat-renamed", "name": "The Octocat"})
	raw, err := db.SelectOne[string](c.Context(), "select github_token from users where github_id = ?", 583231)
	require.NoError(t, err)
	assert.NotContains(t, raw, "ghu_second")
	tok, err := models.GitHubToken(c.Context(), userID(t, c, 583231))
	require.NoError(t, err)
	assert.Equal(t, "ghu_second", tok.Access)
	assert.Equal(t, "ghr_refresh", tok.Refresh)
}

func TestSignIn_UserCancels_RedirectsHomeSignedOut(t *testing.T) {
	c := newSignIn(t)

	c.FakeSocialDenied(social.GitHub).Get("/auth/github/callback").AssertRedirect("/")
	c.AssertDatabaseCount("users", 0)
	c.GetJSON("/ui/me").AssertUnauthorized()
}

func TestAuthState_ServerGuest_IsSignedOut(t *testing.T) {
	newSignIn(t).GetJSON("/ui/auth/state").AssertOK().AssertJSONPath("is_authenticated", false)
}

func TestLogout_Server_EndsTheSessionAndKeepsTheToken(t *testing.T) {
	c := newSignIn(t)
	c.FakeSocial(social.GitHub, octocat("ghu_first")).Get("/auth/github/callback").AssertRedirect("/")

	c.PostJSON("/ui/auth/logout", nil).AssertNoContent()

	c.GetJSON("/ui/me").AssertUnauthorized()
	tok, err := models.GitHubToken(c.Context(), userID(t, c, 583231))
	require.NoError(t, err)
	assert.Equal(t, "ghu_first", tok.Access)
}

func TestLogout_AnotherBrowser_StaysRemembered(t *testing.T) {
	c := newSignIn(t)
	laptop, phone := c.NewBrowser(), c.NewBrowser()
	for _, browser := range []*laraveltest.Client{laptop, phone} {
		browser.FakeSocial(social.GitHub, octocat("ghu_first")).Get("/auth/github/callback").AssertRedirect("/")
	}

	laptop.PostJSON("/ui/auth/logout", nil).AssertNoContent()

	// Past the session's lifetime, only the "remember me" cookie signs a browser in.
	c.Travel(24 * time.Hour)
	laptop.GetJSON("/ui/me").AssertUnauthorized()
	phone.GetJSON("/ui/me").AssertOK()
}

// userID returns the ID of the user with githubID; MySQL doesn't reuse the IDs a rolled-back test used.
func userID(t *testing.T, c *laraveltest.Client, githubID int64) int64 {
	t.Helper()
	id, err := db.SelectOne[int64](c.Context(), "select id from users where github_id = ?", githubID)
	require.NoError(t, err)
	return id
}

// memKeyring is an in-memory keyring.Store.
type memKeyring map[string]string

func (m memKeyring) Set(svc, acct, pwd string) error { m[svc+":"+acct] = pwd; return nil }

func (m memKeyring) Get(svc, acct string) (string, error) {
	v, ok := m[svc+":"+acct]
	if !ok {
		return "", gokeyring.ErrNotFound
	}
	return v, nil
}

func (m memKeyring) Delete(svc, acct string) error {
	if _, ok := m[svc+":"+acct]; !ok {
		return gokeyring.ErrNotFound
	}
	delete(m, svc+":"+acct)
	return nil
}

const legacyEntry = "com.gitura.app:github-token"

func TestMoveKeyringToken_TokenInKeyring_CopiesThenDeletes(t *testing.T) {
	c := tests.NewDesktop(t)
	k := memKeyring{legacyEntry: "gho_desktop"}

	require.NoError(t, models.MoveKeyringToken(c.Context(), k))

	u, err := models.LocalUser(c.Context())
	require.NoError(t, err)
	require.NotNil(t, u.GitHubToken)
	assert.Equal(t, "gho_desktop", u.GitHubToken.Value.Access)
	assert.Empty(t, k)
	require.NoError(t, models.MoveKeyringToken(c.Context(), k), "a second start has nothing to move")
}

func TestMoveKeyringToken_WriteFails_LeavesTheKeyring(t *testing.T) {
	c := tests.NewDesktop(t)
	_, err := models.LocalUser(c.Context())
	require.NoError(t, err)
	_, err = db.Exec(c.Context(), "create trigger refuse_token before update of github_token on users begin select raise(abort, 'disk full'); end")
	require.NoError(t, err)
	k := memKeyring{legacyEntry: "gho_desktop"}

	err = models.MoveKeyringToken(c.Context(), k)

	require.Error(t, err)
	assert.Equal(t, "gho_desktop", k[legacyEntry])
	u, err := model.Query[models.User]().WhereEq("local", true).First(c.Context())
	require.NoError(t, err)
	assert.Nil(t, u.GitHubToken)
}

func TestMoveKeyringToken_KeyringFails_ReturnsTheError(t *testing.T) {
	c := tests.NewDesktop(t)
	require.Error(t, models.MoveKeyringToken(c.Context(), failingKeyring{}))
}

type failingKeyring struct{}

func (failingKeyring) Set(string, string, string) error { return errors.New("locked") }

func (failingKeyring) Get(string, string) (string, error) { return "", errors.New("locked") }

func (failingKeyring) Delete(string, string) error { return errors.New("locked") }

func TestLanding_GuestAtRoot_SeesLandingWithRemoteMedia(t *testing.T) {
	c := newSignIn(t)

	c.Get("/").AssertOK().AssertSee(`data-server`).AssertSee(`src="https://gitura-app.github.io/media/brand/gitura-mark.svg"`)
	c.Get("/?waitlisted").AssertOK().AssertSee("<title>gitura</title>")
}

func TestLanding_SignedInAtRoot_GetsTheApp(t *testing.T) {
	c := newSignIn(t)

	c.FakeSocial(social.GitHub, octocat("ghu_first")).Get("/auth/github/callback").AssertRedirect("/")
	c.Get("/").AssertOK().AssertSee("<title>gitura</title>")
}
