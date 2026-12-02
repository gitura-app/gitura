package ghapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runGraphQLAgainst(t *testing.T, handler http.HandlerFunc) error {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	orig := githubGraphQLURL
	githubGraphQLURL = srv.URL
	t.Cleanup(func() { githubGraphQLURL = orig })
	return runGraphQL(context.Background(), srv.Client(), "query{viewer{login}}", nil, nil)
}

func TestRunGraphQL_PrimaryRateLimit_ReturnsRateLimitErrorWithReset(t *testing.T) {
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	err := runGraphQLAgainst(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	})

	var rl *github.RateLimitError
	require.ErrorAs(t, err, &rl)
	assert.True(t, rl.Rate.Reset.Time.Equal(reset))
}

func TestRunGraphQL_SecondaryRateLimit_ReturnsAbuseErrorWithRetryAfter(t *testing.T) {
	err := runGraphQLAgainst(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"slow down","documentation_url":"https://docs.github.com/graphql/overview/rate-limits-and-node-limits-for-the-graphql-api#secondary-rate-limits"}`))
	})

	var abuse *github.AbuseRateLimitError
	require.ErrorAs(t, err, &abuse)
	assert.Equal(t, 30*time.Second, abuse.GetRetryAfter())
}

func TestRunGraphQL_RateLimitedInBody_ReturnsRateLimitErrorWithReset(t *testing.T) {
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	err := runGraphQLAgainst(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		_, _ = w.Write([]byte(`{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`))
	})

	var rl *github.RateLimitError
	require.ErrorAs(t, err, &rl)
	assert.True(t, rl.Rate.Reset.Time.Equal(reset))
	assert.Contains(t, err.Error(), "github: GraphQL errors: API rate limit exceeded")
}

func TestRunGraphQL_ServerError_IsNoRateLimit(t *testing.T) {
	err := runGraphQLAgainst(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})

	require.EqualError(t, err, "github: GraphQL request returned HTTP 502")
	assert.False(t, isRateLimit(err))
}
