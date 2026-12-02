package ghapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"
)

// githubGraphQLURL is a variable so tests can point it at a fake server.
var githubGraphQLURL = "https://api.github.com/graphql"

type graphQLError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// postGraphQL sends a GraphQL request and returns the response once its HTTP status is OK.
func postGraphQL(ctx context.Context, httpClient *http.Client, query string, vars map[string]any) (*http.Response, error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return nil, fmt.Errorf("github: marshal GraphQL request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, githubGraphQLURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("github: create GraphQL request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: GraphQL request failed: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("auth: GitHub API returned 401 — token invalid or missing 'repo' scope")
	}
	if resp.StatusCode != http.StatusOK {
		defer func() { _ = resp.Body.Close() }()
		// Typed like go-github's REST errors, so callers can wait for the reset.
		if err := github.CheckResponse(resp); isRateLimit(err) {
			return nil, fmt.Errorf("github: GraphQL request rate limited: %w", err)
		}
		return nil, fmt.Errorf("github: GraphQL request returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func isRateLimit(err error) bool {
	var rl *github.RateLimitError
	var abuse *github.AbuseRateLimitError
	return errors.As(err, &rl) || errors.As(err, &abuse)
}

// rateLimited is the error for a GraphQL answer whose errors include RATE_LIMITED, which GitHub sends
// with status 200; nil when none do.
func rateLimited(resp *http.Response, errs []graphQLError) error {
	for _, e := range errs {
		if e.Type != "RATE_LIMITED" {
			continue
		}
		var rate github.Rate
		if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			rate.Reset = github.Timestamp{Time: time.Unix(reset, 0)}
		}
		return &github.RateLimitError{Rate: rate, Response: resp, Message: e.Message}
	}
	return nil
}

// runGraphQL posts a GraphQL request and decodes its "data" into out (when non-nil).
func runGraphQL(ctx context.Context, httpClient *http.Client, query string, vars map[string]any, out any) error {
	resp, err := postGraphQL(ctx, httpClient, query, vars)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	var gqlResp struct {
		Data   json.RawMessage `json:"data"`
		Errors []graphQLError  `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gqlResp); err != nil {
		return fmt.Errorf("github: decode GraphQL response: %w", err)
	}
	// Data is decoded even alongside errors: a partial answer (some nodes null) is still useful to callers that want it.
	partial := len(gqlResp.Data) > 0 && string(gqlResp.Data) != "null"
	var decodeErr error
	if out != nil && (len(gqlResp.Errors) == 0 || partial) {
		if err := json.Unmarshal(gqlResp.Data, out); err != nil {
			decodeErr = fmt.Errorf("github: decode GraphQL data: %w", err)
		}
	}
	if len(gqlResp.Errors) > 0 {
		msgs := make([]string, len(gqlResp.Errors))
		for i, e := range gqlResp.Errors {
			msgs[i] = e.Message
		}
		return errors.Join(fmt.Errorf("github: GraphQL errors: %s", strings.Join(msgs, "; ")), rateLimited(resp, gqlResp.Errors), decodeErr)
	}
	return decodeErr
}
