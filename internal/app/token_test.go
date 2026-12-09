package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/auth/social"
	"golang.org/x/oauth2"

	"app/internal/testdb"
	"app/models"
)

// fakeGitHubTokens answers GitHub's refresh grant with access token "ghu_2" and refresh token "ghr_2".
func fakeGitHubTokens(t *testing.T, calls *atomic.Int32) *oauth2.Config {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, "refresh_token", r.PostForm.Get("grant_type"))
		assert.Equal(t, "ghr_1", r.PostForm.Get("refresh_token"))
		assert.Equal(t, "Iv1.test", r.PostForm.Get("client_id"))
		assert.Equal(t, "secret", r.PostForm.Get("client_secret"))
		w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
		_, _ = w.Write([]byte(url.Values{
			"access_token": {"ghu_2"}, "refresh_token": {"ghr_2"}, "expires_in": {"28800"}, "token_type": {"bearer"},
		}.Encode()))
	}))
	t.Cleanup(srv.Close)
	return &oauth2.Config{
		ClientID: "Iv1.test", ClientSecret: "secret",
		Endpoint: oauth2.Endpoint{TokenURL: srv.URL + "/login/oauth/access_token", AuthStyle: oauth2.AuthStyleInParams},
	}
}

func TestTokenSource_TokenAboutToExpire_RefreshesAndSavesTheRotatedToken(t *testing.T) {
	ctx, user := testdb.Context(t)
	old := social.Token{Access: "ghu_1", Refresh: "ghr_1", ExpiresAt: time.Now().Add(30 * time.Second), Scopes: []string{}}
	require.NoError(t, models.SaveGitHubToken(ctx, user, &old))
	var calls atomic.Int32
	ts := tokenSource(ctx, fakeGitHubTokens(t, &calls), user, old)

	first, err := ts.Token()
	require.NoError(t, err)
	second, err := ts.Token()
	require.NoError(t, err)

	assert.Equal(t, "ghu_2", first.AccessToken)
	assert.Equal(t, "ghu_2", second.AccessToken)
	assert.Equal(t, int32(1), calls.Load())
	saved, err := models.GitHubToken(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, "ghu_2", saved.Access)
	assert.Equal(t, "ghr_2", saved.Refresh)
	assert.WithinDuration(t, time.Now().Add(8*time.Hour), saved.ExpiresAt, time.Minute)
}

func TestTokenSource_TokenStillValid_UsesItWithoutRefreshing(t *testing.T) {
	ctx, user := testdb.Context(t)
	tok := social.Token{Access: "ghu_1", Refresh: "ghr_1", ExpiresAt: time.Now().Add(time.Hour)}
	var calls atomic.Int32

	got, err := tokenSource(ctx, fakeGitHubTokens(t, &calls), user, tok).Token()

	require.NoError(t, err)
	assert.Equal(t, "ghu_1", got.AccessToken)
	assert.Zero(t, calls.Load())
}

func TestTokenSource_NoRefreshConfig_NeverRefreshes(t *testing.T) {
	ctx, user := testdb.Context(t)
	tok := social.Token{Access: "gho_desktop"}

	got, err := tokenSource(ctx, nil, user, tok).Token()

	require.NoError(t, err)
	assert.Equal(t, "gho_desktop", got.AccessToken)
}
