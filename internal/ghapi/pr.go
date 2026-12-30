package ghapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/model"
)

// FetchPR fetches a single pull request from GitHub using the REST API.
// It returns a populated PullRequestSummary on success.
// On HTTP 404 the error is prefixed with "notfound:".
// On any other API error the error is prefixed with "github:".
func FetchPR(ctx context.Context, client *github.Client, owner, repo string, number int) (*model.PullRequestSummary, error) {
	pr, resp, err := client.PullRequests.Get(ctx, owner, repo, number)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("notfound: pull request %s/%s#%d not found", owner, repo, number)
		}
		return nil, fmt.Errorf("github: fetch PR %s/%s#%d: %w", owner, repo, number, err)
	}

	summary := &model.PullRequestSummary{
		ID:           pr.GetID(),
		Number:       pr.GetNumber(),
		Title:        pr.GetTitle(),
		State:        pr.GetState(),
		IsDraft:      pr.GetDraft(),
		HasConflicts: pr.GetMergeableState() == "dirty",
		Body:         pr.GetBody(),
		HeadBranch:   pr.GetHead().GetRef(),
		HeadOwner:    pr.GetHead().GetRepo().GetOwner().GetLogin(),
		HeadRepo:     pr.GetHead().GetRepo().GetName(),
		BaseBranch:   pr.GetBase().GetRef(),
		HeadSHA:      pr.GetHead().GetSHA(),
		NodeID:       pr.GetNodeID(),
		HTMLURL:      pr.GetHTMLURL(),
		AuthorLogin:  pr.GetUser().GetLogin(),
		Owner:        owner,
		Repo:         repo,
	}
	if stack := pr.GetStack(); stack != nil && stack.Base != nil {
		summary.StackBase = stack.Base.Ref
		summary.StackNumber = stack.GetNumber()
		summary.StackPosition = stack.GetPosition()
		summary.StackSize = stack.GetSize()
	}
	if pr.GetMerged() {
		summary.State = "merged"
	}
	for _, l := range pr.Labels {
		summary.Labels = append(summary.Labels, model.LabelDTO{Name: l.GetName(), Color: l.GetColor(), Description: l.GetDescription()})
	}
	return summary, nil
}

// MergePR merges with method "merge", "squash" or "rebase". GitHub rejects the merge
// if the head moved past headSHA, so the user only merges commits they have seen.
func MergePR(ctx context.Context, client *github.Client, owner, repo string, number int, headSHA, method string) error {
	if _, _, err := client.PullRequests.Merge(ctx, owner, repo, number, "", &github.PullRequestOptions{SHA: headSHA, MergeMethod: method}); err != nil {
		return fmt.Errorf("github: merge PR %s/%s#%d: %w", owner, repo, number, err)
	}
	return nil
}

const (
	stackMergePoll = 2 * time.Second
	// stackMergeWait must stay under the PR routes' timeout, so the user gets an answer.
	stackMergeWait = 4 * time.Minute
)

// MergeStackedPR merges a pull request in a GitHub stack, and every open one below it, into the stack's base, and
// waits for the outcome. GitHub refuses MergePR for these. method and headSHA are as for MergePR.
func MergeStackedPR(ctx context.Context, client *github.Client, owner, repo string, number int, headSHA, method string) error {
	ctx, cancel := context.WithTimeout(ctx, stackMergeWait)
	defer cancel()
	fail := func(err error) error {
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New("GitHub is still merging. Refresh to check the result")
		}
		return fmt.Errorf("github: merge stacked PR %s/%s#%d: %w", owner, repo, number, err)
	}
	result, err := requestMerge(ctx, client, owner, repo, number, github.PullRequestMergeAsyncRequest{
		SHA: &headSHA, MergeMethod: &method,
		// The default would put the PR in a merge queue, where method is ignored and nothing is merged yet.
		MergeAction: new("direct_merge"),
	})
	if err != nil {
		return fail(err)
	}
	uuid := result.GetDetails().GetUUID()
	for result.GetStatus() == "pending" {
		select {
		case <-ctx.Done():
			return fail(ctx.Err())
		case <-time.After(stackMergePoll):
		}
		if result, _, err = client.PullRequests.GetMergeAsyncResult(ctx, owner, repo, number, uuid); err != nil {
			return fail(err)
		}
	}
	if result.GetStatus() != "merged" {
		return fail(errors.New(cmp.Or(result.GetDetails().GetMessage(), "GitHub answered "+result.GetStatus())))
	}
	return nil
}

// FetchStack returns the pull requests of a stack, bottom first. The error is prefixed with "notfound:" once the stack
// is gone.
func FetchStack(ctx context.Context, client *github.Client, owner, repo string, stack int) ([]model.StackedPR, error) {
	details, resp, err := client.PullRequests.GetStack(ctx, owner, repo, stack)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("notfound: this stack is gone from %s/%s. Refresh to update the pull request", owner, repo)
		}
		return nil, fmt.Errorf("github: fetch stack %d of %s/%s: %w", stack, owner, repo, err)
	}
	prs := make([]model.StackedPR, 0, len(details.PullRequests))
	for _, pr := range details.PullRequests {
		state := pr.State
		if pr.MergedAt != nil {
			state = "merged"
		}
		prs = append(prs, model.StackedPR{Number: pr.Number, Title: pr.Title, State: state, HeadSHA: pr.Head.GetSHA(), IsDraft: pr.Draft, HTMLURL: pr.HTMLURL})
	}
	return prs, nil
}

// requestMerge asks GitHub to merge in the background. go-github returns the usual 202 answer as an error.
func requestMerge(ctx context.Context, client *github.Client, owner, repo string, number int, body github.PullRequestMergeAsyncRequest) (*github.PullRequestMergeAsyncResult, error) {
	result, _, err := client.PullRequests.MergeAsync(ctx, owner, repo, number, body)
	var accepted *github.AcceptedError
	if !errors.As(err, &accepted) {
		return result, err
	}
	result = &github.PullRequestMergeAsyncResult{}
	return result, json.Unmarshal(accepted.Raw, result)
}

// ClosePR closes the pull request without merging.
func ClosePR(ctx context.Context, client *github.Client, owner, repo string, number int) error {
	if _, _, err := client.PullRequests.Edit(ctx, owner, repo, number, &github.PullRequest{State: new("closed")}); err != nil {
		return fmt.Errorf("github: close PR %s/%s#%d: %w", owner, repo, number, err)
	}
	return nil
}

// FindPRByBranch returns the number of the newest PR whose head is branch in owner/repo.
// PRs from forks are not matched. On no match the error is prefixed with "notfound:".
func FindPRByBranch(ctx context.Context, client *github.Client, owner, repo, branch string) (int, error) {
	prs, _, err := client.PullRequests.List(ctx, owner, repo, &github.PullRequestListOptions{
		Head:    owner + ":" + branch,
		State:   "all",
		PerPage: 1,
	})
	if err != nil {
		return 0, fmt.Errorf("github: find PR for branch %s in %s/%s: %w", branch, owner, repo, err)
	}
	if len(prs) == 0 {
		return 0, fmt.Errorf("notfound: no pull request for branch %s in %s/%s", branch, owner, repo)
	}
	return prs[0].GetNumber(), nil
}
