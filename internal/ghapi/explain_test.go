package ghapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExplain_GitHubRefusal_KeepsOnlyItsReason(t *testing.T) {
	for body, want := range map[string]string{
		`{"message":"Validation Failed","errors":[{"message":"the pull request is locked"}]}`:         "github: merge: Validation Failed: the pull request is locked",
		`{"message":"Validation Failed","errors":[{"resource":"X","field":"body","code":"missing"}]}`: "github: merge: Validation Failed: body missing",
		`{"message":"Not Found"}`: "github: merge: Not Found",
		`{}`:                      "github: merge: Unprocessable Entity",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(body))
		}))
		base, err := url.Parse(srv.URL + "/")
		require.NoError(t, err)
		client, err := github.NewClient(github.WithURLs(new(base.String()), nil))
		require.NoError(t, err)
		_, _, err = client.PullRequests.Merge(t.Context(), "o", "r", 1, "", nil)
		srv.Close()
		require.Error(t, err)
		assert.Equal(t, want, Explain(fmt.Errorf("github: merge: %w", err)))
	}
}

func TestExplain_NoAnswer_LeavesOutTheAddress(t *testing.T) {
	err := fmt.Errorf("github: merge: %w", &url.Error{Op: "Post", URL: "https://api.github.com/x", Err: errors.New("connection refused")})
	assert.Equal(t, "github: merge: connection refused", Explain(err))
	assert.Equal(t, "validation: no", Explain(errors.New("validation: no")))
}
