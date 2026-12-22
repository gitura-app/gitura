package ghapi

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"app/internal/testgithub"
)

// newTestClient returns a go-github client whose REST calls go to srv.
func newTestClient(t *testing.T, srv *httptest.Server) *github.Client {
	t.Helper()
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	return client
}

// TestNewClientFrom_Token_ReturnsNonNilClient verifies that NewClientFrom returns a usable
// go-github client with a non-empty base URL.
func TestNewClientFrom_Token_ReturnsNonNilClient(t *testing.T) {
	client, err := NewClientFrom(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "test-token"}), "test-token")
	require.NoError(t, err)
	assert.NotEmpty(t, client.BaseURL())
}

// TestNewHTTPClientFrom_Token_ReturnsNonNilClient verifies that NewHTTPClientFrom returns a
// non-nil *http.Client.
func TestNewHTTPClientFrom_Token_ReturnsNonNilClient(t *testing.T) {
	client := NewHTTPClientFrom(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "test-token"}), "test-token")
	require.NotNil(t, client)
}

func TestNewHTTPClientFrom_SharedTokenSource_KeepsItsEarlyRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var sent []string
		testgithub.Serve(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			sent = append(sent, r.Header.Get("Authorization"))
		}))
		first := &oauth2.Token{AccessToken: "one", Expiry: time.Now().Add(2 * time.Minute)}
		ts := oauth2.ReuseTokenSourceWithExpiry(first, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "two"}), time.Minute)
		get := func() {
			resp, err := NewHTTPClientFrom(ts, "one").Get("https://api.github.com/user")
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
		}

		get()
		time.Sleep(90 * time.Second)
		get()

		assert.Equal(t, []string{"Bearer one", "Bearer two"}, sent, "30 seconds before it expires, the token is replaced")
	})
}

func TestNewHTTPClientFrom_ClientsShareATokenSource_DoNotRace(t *testing.T) {
	testgithub.Serve(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "one"})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			resp, err := NewHTTPClientFrom(ts, "one").Get("https://api.github.com/user")
			if assert.NoError(t, err) {
				assert.NoError(t, resp.Body.Close())
			}
		})
	}
	wg.Wait()
}
