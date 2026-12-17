// Package ghapi wraps the GitHub REST and GraphQL APIs the app uses and maps
// their responses to model DTOs. Errors are prefixed with "github:" (or "auth:" on 401).
package ghapi

import (
	"context"
	"net/http"

	"github.com/google/go-github/v93/github"
	"golang.org/x/oauth2"
)

// NewClientFrom returns a go-github client authenticated with ts's current token; scope keeps its ETag cache
// apart from other accounts' (see NewHTTPClientFrom).
func NewClientFrom(ts oauth2.TokenSource, scope string) (*github.Client, error) {
	return github.NewClient(github.WithHTTPClient(NewHTTPClientFrom(ts, scope)))
}

// NewHTTPClientFrom returns a plain *http.Client authenticated with ts's current token, which may change as it
// refreshes, for raw calls such as GraphQL requests. GET responses are cached process-wide and revalidated with
// their ETag, kept per scope, the same for every token of one sign-in, such as its first access token.
func NewHTTPClientFrom(ts oauth2.TokenSource, scope string) *http.Client {
	client := oauth2.NewClient(context.Background(), ts)
	client.Transport = newETagTransport(client.Transport, scope, sharedETagCache)
	return client
}
