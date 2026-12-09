// Package github provides a factory for creating authenticated GitHub API clients
// and helpers for querying the GitHub Search API.
package ghapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/model"
)

// repoFromURL extracts the owner and repository name from a GitHub API
// repository URL of the form https://api.github.com/repos/owner/repo.
// Returns empty strings when the URL cannot be parsed.
func repoFromURL(repoURL string) (owner, repo string) {
	trimmed := strings.TrimPrefix(repoURL, "https://api.github.com/repos/")
	parts := strings.SplitN(trimmed, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", ""
	}
	return parts[0], parts[1]
}

// runQuery executes a paginated GitHub Search Issues query and returns all
// results. Returns the issues, whether any page had incomplete_results, and
// any error encountered.
func runQuery(
	ctx context.Context,
	client *github.Client,
	query string,
) ([]*github.Issue, bool, error) {
	opts := &github.SearchOptions{
		Sort:    "updated",
		Order:   "desc",
		PerPage: 100,
	}

	var all []*github.Issue
	incomplete := false

	for {
		result, resp, err := client.Search.Issues(ctx, query, opts)
		if err != nil {
			return all, incomplete, err
		}
		if result.GetIncompleteResults() {
			incomplete = true
		}
		all = append(all, result.Issues...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	return all, incomplete, nil
}

// issueToItem converts a *github.Issue from the Search API to a PRListItem,
// tagging the involvement types relative to the authenticated user's login.
// Returns (item, true) on success; (zero, false) when required fields are missing.
func issueToItem(issue *github.Issue, login string) (model.PRListItem, bool) {
	owner, repo := repoFromURL(issue.GetRepositoryURL())
	if owner == "" || repo == "" {
		return model.PRListItem{}, false
	}
	if issue.GetTitle() == "" || issue.GetHTMLURL() == "" {
		return model.PRListItem{}, false
	}

	// Derive involvement tags so the frontend can apply involvement toggles locally.
	// Since the query already uses is:pr, all results are pull requests — we do not
	// need to check PullRequestLinks. The reviewer tag is a best-effort approximation:
	// the Search API does not expose requested_reviewers, so anyone involved who is
	// neither the author nor an assignee is tagged as reviewer.
	isAuthor := strings.EqualFold(issue.GetUser().GetLogin(), login)

	isAssignee := false
	for _, a := range issue.Assignees {
		if strings.EqualFold(a.GetLogin(), login) {
			isAssignee = true
			break
		}
	}

	isReviewer := !isAuthor && !isAssignee

	state := issue.GetState()
	if !issue.GetPullRequestLinks().GetMergedAt().IsZero() {
		state = "merged"
	}

	return model.PRListItem{
		Number:      issue.GetNumber(),
		Title:       issue.GetTitle(),
		Owner:       owner,
		Repo:        repo,
		AuthorLogin: issue.GetUser().GetLogin(),
		CreatedAt:   issue.GetCreatedAt().Time.UTC().Format(time.RFC3339),
		UpdatedAt:   issue.GetUpdatedAt().Time.UTC().Format(time.RFC3339),
		HTMLURL:     issue.GetHTMLURL(),
		IsDraft:     issue.GetDraft(),
		State:       state,
		IsAuthor:    isAuthor,
		IsAssignee:  isAssignee,
		IsReviewer:  isReviewer,
		NodeID:      issue.GetNodeID(),
	}, true
}

func mapSearchError(err error) (model.PRListResult, bool) {
	// Check for transient GitHub service-side failures first.
	var ghErr *github.ErrorResponse
	if errors.As(err, &ghErr) && ghErr.Response != nil {
		status := ghErr.Response.StatusCode
		if status >= 500 {
			return model.PRListResult{
				Error: "github service unavailable; please refresh shortly",
			}, true
		}
	}

	// Check for primary rate limit.
	if rateLimitErr, ok := errors.AsType[*github.RateLimitError](err); ok {
		resetAt := rateLimitErr.Rate.Reset.Time.UTC().Format(time.RFC3339)
		return model.PRListResult{
			RateLimitReset: resetAt,
			Error:          "rate limit exceeded",
		}, true
	}

	// Check for secondary / abuse rate limit.
	if abuseErr, ok := errors.AsType[*github.AbuseRateLimitError](err); ok {
		retryAfter := ""
		if d := abuseErr.GetRetryAfter(); d > 0 {
			retryAfter = time.Now().UTC().Add(d).Format(time.RFC3339)
		}
		return model.PRListResult{
			RateLimitReset: retryAfter,
			Error:          "secondary rate limit exceeded",
		}, true
	}

	return model.PRListResult{Error: fmt.Sprintf("search error: %v", err)}, true
}

// SearchOpenPRs fetches all open pull requests involving the authenticated user
// using a single GitHub Search query with the involves: qualifier. Results are
// tagged with IsAuthor, IsAssignee, IsReviewer for client-side filtering.
//
// On success, Result.Items is sorted by UpdatedAt descending and contains all
// PRs up to the GitHub Search API limit (1,000 per query).
// On rate limit exhaustion, Result.RateLimitReset is set (RFC3339) and
// Result.Error is non-empty — the caller should surface this to the user.
func SearchOpenPRs(
	ctx context.Context,
	client *github.Client,
	login string,
	filters model.PRListFilters,
) (model.PRListResult, error) {
	// Build query: involves: covers author, assignee, review-requested, and mentioned.
	// All other filter fields (repo, org, author, date) are applied client-side.
	parts := []string{"is:pr", "is:open", "archived:false", fmt.Sprintf("involves:%s", login)}
	if !filters.IncludeDrafts {
		parts = append(parts, "draft:false")
	}
	query := strings.Join(parts, " ")

	log.Printf("[SearchOpenPRs] query=%q login=%q", query, login)

	issues, incomplete, err := runQuery(ctx, client, query)
	if err == nil {
		_ = incomplete
	}
	if err != nil {
		result, _ := mapSearchError(err)
		return result, nil
	}

	// Sort by UpdatedAt descending.
	sort.Slice(issues, func(i, j int) bool {
		return issues[i].GetUpdatedAt().After(issues[j].GetUpdatedAt().Time)
	})

	// Convert to DTOs, tagging involvement types.
	items := make([]model.PRListItem, 0, len(issues))
	for _, issue := range issues {
		item, ok := issueToItem(issue, login)
		if !ok {
			continue
		}
		log.Printf("[SearchOpenPRs] item #%d %q is_author=%v is_assignee=%v is_reviewer=%v", item.Number, item.Title, item.IsAuthor, item.IsAssignee, item.IsReviewer)
		items = append(items, item)
	}

	log.Printf("[SearchOpenPRs] total issues=%d items=%d incomplete=%v", len(issues), len(items), incomplete)

	return model.PRListResult{
		Items:             items,
		IncompleteResults: incomplete,
	}, nil
}

// SearchPRs returns the 20 most recently updated pull requests matching text, a GitHub search
// query that may carry its own qualifiers (repo:, author:, is:closed, ...). Errors are reported
// in Result.Error, as for SearchOpenPRs.
func SearchPRs(ctx context.Context, client *github.Client, login, text string) model.PRListResult {
	opts := &github.SearchOptions{Sort: "updated", Order: "desc", ListOptions: github.ListOptions{PerPage: 20}}
	result, _, err := client.Search.Issues(ctx, "is:pr archived:false "+text, opts)
	if err != nil {
		mapped, _ := mapSearchError(err)
		return mapped
	}
	items := make([]model.PRListItem, 0, len(result.Issues))
	for _, issue := range result.Issues {
		if item, ok := issueToItem(issue, login); ok {
			items = append(items, item)
		}
	}
	return model.PRListResult{Items: items, IncompleteResults: result.GetIncompleteResults()}
}
