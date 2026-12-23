package ghapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"app/internal/model"
)

const (
	// prsPerQuery is how many pull requests one request asks for.
	prsPerQuery = 25
	// maxPRPages bounds how many pages of 100 threads or checks are read for one pull request.
	maxPRPages = 10
	// maxFailures bounds PRChecks.Failures.
	maxFailures = 20
)

const checkContextFields = `
  pageInfo { hasNextPage endCursor }
  nodes {
    ... on CheckRun { name status conclusion detailsUrl }
    ... on StatusContext { context state targetUrl }
  }`

// Submitted reviews only: the viewer's own pending review is no news to them.
const prStatusFragment = `
fragment status on PullRequest {
  id title state isDraft url updatedAt
  author { login }
  headRefName headRefOid baseRefName
  mergeable reviewDecision
  comments { totalCount }
  reviews(states: [APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED]) { totalCount }
  reviewThreads(first: 100) { totalCount pageInfo { hasNextPage endCursor } nodes { isResolved } }
  statusCheckRollup {
    contexts(first: 100) {
      checkRunCountsByState { state count }
      statusContextCountsByState { state count }` + checkContextFields + `
    }
  }
}`

const prRestQuery = `
query($id: ID!, $threads: String, $checks: String, $moreThreads: Boolean!, $moreChecks: Boolean!) {
  node(id: $id) {
    ... on PullRequest {
      reviewThreads(first: 100, after: $threads) @include(if: $moreThreads) {
        pageInfo { hasNextPage endCursor }
        nodes { isResolved }
      }
      statusCheckRollup @include(if: $moreChecks) {
        contexts(first: 100, after: $checks) {` + checkContextFields + `
        }
      }
    }
  }
}`

// associatedPullRequests ignores orderBy and lists the oldest first, hence last.
// shortcut: 50 pull requests per list, page them if a branch name shared by more forks hides one.
const prHeadFragment = `
fragment head on PullRequest {
  number state createdAt headRefName
  headRepository { nameWithOwner }
  repository { name nameWithOwner isFork owner { login } }
}`

// aliasQuery asks for many repositories in one request. The templates get the alias's index as %[1]d.
type aliasQuery struct {
	params   string
	field    string
	fragment string
}

var prStatusQuery = aliasQuery{
	params:   `$owner%[1]d: String!, $repo%[1]d: String!, $number%[1]d: Int!, `,
	field:    "a%[1]d: repository(owner: $owner%[1]d, name: $repo%[1]d) { pullRequest(number: $number%[1]d) { ...status } }\n",
	fragment: prStatusFragment,
}

var prHeadQuery = aliasQuery{
	params: `$owner%[1]d: String!, $repo%[1]d: String!, $branch%[1]d: String!, $ref%[1]d: String!, `,
	field: `a%[1]d: repository(owner: $owner%[1]d, name: $repo%[1]d) {
  nameWithOwner
  defaultBranchRef { name }
  ref(qualifiedName: $ref%[1]d) {
    open: associatedPullRequests(states: OPEN, last: 50) { nodes { ...head } }
    recent: associatedPullRequests(last: 50) { nodes { ...head } }
  }
  pullRequests(headRefName: $branch%[1]d, first: 50, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { ...head } }
  parent {
    nameWithOwner
    pullRequests(headRefName: $branch%[1]d, first: 50, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { ...head } }
  }
}
`,
	fragment: prHeadFragment,
}

type gqlPage[T any] struct {
	TotalCount int             `json:"totalCount"`
	PageInfo   graphQLPageInfo `json:"pageInfo"`
	Nodes      []T             `json:"nodes"`
}

// add appends the page that follows p.
func (p *gqlPage[T]) add(next gqlPage[T]) {
	p.Nodes = append(p.Nodes, next.Nodes...)
	p.PageInfo = next.PageInfo
}

type gqlTotal struct {
	TotalCount int `json:"totalCount"`
}

type gqlStateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

// gqlCheck is a CheckRun (name, status, conclusion, detailsUrl) or a StatusContext (context, state, targetUrl).
type gqlCheck struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	DetailsURL string `json:"detailsUrl"`
	Context    string `json:"context"`
	State      string `json:"state"`
	TargetURL  string `json:"targetUrl"`
}

type gqlContexts struct {
	gqlPage[gqlCheck]
	CheckRunCounts []gqlStateCount `json:"checkRunCountsByState"`
	StatusCounts   []gqlStateCount `json:"statusContextCountsByState"`
}

type gqlPRStatus struct {
	ID             string       `json:"id"`
	Title          string       `json:"title"`
	State          string       `json:"state"`
	IsDraft        bool         `json:"isDraft"`
	URL            string       `json:"url"`
	UpdatedAt      string       `json:"updatedAt"`
	Author         graphQLActor `json:"author"`
	HeadRefName    string       `json:"headRefName"`
	HeadRefOid     string       `json:"headRefOid"`
	BaseRefName    string       `json:"baseRefName"`
	Mergeable      string       `json:"mergeable"`
	ReviewDecision string       `json:"reviewDecision"`
	Comments       gqlTotal     `json:"comments"`
	Reviews        gqlTotal     `json:"reviews"`
	ReviewThreads  gqlPage[struct {
		IsResolved bool `json:"isResolved"`
	}] `json:"reviewThreads"`
	// Rollup is nil without checks, and when the token may not read them.
	Rollup *struct {
		Contexts gqlContexts `json:"contexts"`
	} `json:"statusCheckRollup"`
}

type gqlPRRepository struct {
	PullRequest *gqlPRStatus `json:"pullRequest"`
}

type gqlHeadPR struct {
	Number         int    `json:"number"`
	State          string `json:"state"`
	CreatedAt      string `json:"createdAt"`
	HeadRefName    string `json:"headRefName"`
	HeadRepository *struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"headRepository"`
	Repository struct {
		Name          string `json:"name"`
		NameWithOwner string `json:"nameWithOwner"`
		IsFork        bool   `json:"isFork"`
		Owner         struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"repository"`
}

type gqlHeadRepository struct {
	NameWithOwner    string `json:"nameWithOwner"`
	DefaultBranchRef struct {
		Name string `json:"name"`
	} `json:"defaultBranchRef"`
	Ref struct {
		Open   gqlPage[gqlHeadPR] `json:"open"`
		Recent gqlPage[gqlHeadPR] `json:"recent"`
	} `json:"ref"`
	PullRequests gqlPage[gqlHeadPR] `json:"pullRequests"`
	Parent       struct {
		NameWithOwner string             `json:"nameWithOwner"`
		PullRequests  gqlPage[gqlHeadPR] `json:"pullRequests"`
	} `json:"parent"`
}

// FetchPRStatuses reads the status of many pull requests, aligned with ids and named as they are.
// An entry is nil when GitHub has no such pull request or the viewer can't see it. With an error, the
// entries read before it are still returned, and a nil one may only mean that it was not read.
func FetchPRStatuses(ctx context.Context, httpClient *http.Client, ids []model.PRID) ([]*model.PRStatus, error) {
	vars := make([]map[string]any, len(ids))
	for i, id := range ids {
		vars[i] = map[string]any{"owner": id.Owner, "repo": id.Repo, "number": id.Number}
	}
	repos, goOn, err := runAliases[gqlPRRepository](ctx, httpClient, prStatusQuery, vars)
	errs := []error{err}
	out := make([]*model.PRStatus, len(ids))
	for i, repo := range repos {
		if repo == nil || repo.PullRequest == nil {
			continue
		}
		if goOn {
			goOn, err = readRest(ctx, httpClient, repo.PullRequest)
			errs = append(errs, err)
		}
		out[i] = mapPRStatus(ids[i], repo.PullRequest)
	}
	return out, errors.Join(errs...)
}

// LookupPRs finds the pull request whose head is each branch, aligned with heads: an open one first, then the
// newest. An entry is nil when there is none; a repository's default branch only matches an open one. With an
// error, a nil entry may only mean that it was not read.
func LookupPRs(ctx context.Context, httpClient *http.Client, heads []model.PRHead) ([]*model.PRStatus, error) {
	vars := make([]map[string]any, len(heads))
	for i, h := range heads {
		vars[i] = map[string]any{"owner": h.Owner, "repo": h.Repo, "branch": h.Branch, "ref": "refs/heads/" + h.Branch}
	}
	out := make([]*model.PRStatus, len(heads))
	repos, _, lookupErr := runAliases[gqlHeadRepository](ctx, httpClient, prHeadQuery, vars)
	if isRateLimit(lookupErr) {
		return out, lookupErr
	}
	var ids []model.PRID
	var at []int
	for i, repo := range repos {
		if repo == nil {
			continue
		}
		if id, ok := repo.pick(heads[i].Branch); ok {
			ids, at = append(ids, id), append(at, i)
		}
	}
	statuses, err := FetchPRStatuses(ctx, httpClient, ids)
	for i, s := range statuses {
		out[at[i]] = s
	}
	return out, errors.Join(lookupErr, err)
}

// runAliases runs q once per entry of vars, prsPerQuery to a request, and returns the answers aligned with vars.
// goOn is false when a request failed in a way that further ones would too.
func runAliases[T any](ctx context.Context, httpClient *http.Client, q aliasQuery, vars []map[string]any) (out []*T, goOn bool, err error) {
	out = make([]*T, len(vars))
	goOn = true
	var errs []error
	for start := 0; start < len(vars) && goOn; start += prsPerQuery {
		end := min(start+prsPerQuery, len(vars))
		var params, fields strings.Builder
		batch := map[string]any{}
		for i := start; i < end; i++ {
			fmt.Fprintf(&params, q.params, i)
			fmt.Fprintf(&fields, q.field, i)
			for name, v := range vars[i] {
				batch[fmt.Sprintf("%s%d", name, i)] = v
			}
		}
		data := map[string]*T{}
		query := "query(" + params.String() + ") {\n" + fields.String() + "}" + q.fragment
		goOn, err = queryVisible(ctx, httpClient, query, batch, &data)
		errs = append(errs, err)
		for i := start; i < end; i++ {
			out[i] = data[fmt.Sprintf("a%d", i)]
		}
	}
	return out, goOn, errors.Join(errs...)
}

// queryVisible is runGraphQL for a query over things the viewer may not see: what GitHub does not find or
// forbids is left null in out and is no error. goOn is false when a further request would fail as well.
func queryVisible(ctx context.Context, httpClient *http.Client, query string, vars map[string]any, out any) (goOn bool, err error) {
	resp, err := postGraphQL(ctx, httpClient, query, vars)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []graphQLError  `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil {
		return false, fmt.Errorf("github: decode GraphQL response: %w", err)
	}
	hasData := len(answer.Data) > 0 && string(answer.Data) != "null"
	if hasData {
		if err := json.Unmarshal(answer.Data, out); err != nil {
			return false, fmt.Errorf("github: decode GraphQL data: %w", err)
		}
	}
	if err := unexpected(answer.Errors, hasData); err != nil {
		limited := rateLimited(resp, answer.Errors)
		return hasData && limited == nil, errors.Join(err, limited)
	}
	if !hasData {
		return false, errors.New("github: GraphQL response has no data")
	}
	return true, nil
}

// unexpected joins the errors that say more than that the viewer can't see something; without data, all of them.
func unexpected(errs []graphQLError, hasData bool) error {
	var msgs []string
	for _, e := range errs {
		if !hasData || (e.Type != "NOT_FOUND" && e.Type != "FORBIDDEN") {
			msgs = append(msgs, e.Message)
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	return fmt.Errorf("github: GraphQL errors: %s", strings.Join(msgs, "; "))
}

// readRest reads the review threads and failed checks that did not fit pr's first page, up to maxPRPages.
func readRest(ctx context.Context, httpClient *http.Client, pr *gqlPRStatus) (goOn bool, err error) {
	for range maxPRPages - 1 {
		moreThreads, moreChecks := pr.ReviewThreads.PageInfo.HasNextPage, pr.lacksFailures()
		if !moreThreads && !moreChecks {
			return true, nil
		}
		vars := map[string]any{"id": pr.ID, "moreThreads": moreThreads, "moreChecks": moreChecks}
		if moreThreads {
			vars["threads"] = pr.ReviewThreads.PageInfo.EndCursor
		}
		if moreChecks {
			vars["checks"] = pr.Rollup.Contexts.PageInfo.EndCursor
		}
		var data struct {
			Node *gqlPRStatus `json:"node"`
		}
		if goOn, err := queryVisible(ctx, httpClient, prRestQuery, vars, &data); err != nil || data.Node == nil {
			return goOn, err
		}
		pr.add(data.Node, moreThreads, moreChecks)
	}
	return true, nil
}

// add appends the asked-for pages of next to pr.
func (pr *gqlPRStatus) add(next *gqlPRStatus, threads, checks bool) {
	if threads {
		pr.ReviewThreads.add(next.ReviewThreads)
	}
	if !checks {
		return
	}
	var page gqlPage[gqlCheck]
	if next.Rollup != nil {
		page = next.Rollup.Contexts.gqlPage
	}
	pr.Rollup.Contexts.add(page)
}

// lacksFailures reports whether failed checks that Failures has room for are on a page not read yet.
func (pr *gqlPRStatus) lacksFailures() bool {
	if pr.Rollup == nil || !pr.Rollup.Contexts.PageInfo.HasNextPage {
		return false
	}
	checks := mapChecks(&pr.Rollup.Contexts)
	return len(checks.Failures) < min(checks.Failed, maxFailures)
}

func mapPRStatus(id model.PRID, pr *gqlPRStatus) *model.PRStatus {
	s := &model.PRStatus{
		PRID:             id,
		Title:            pr.Title,
		State:            strings.ToLower(pr.State),
		IsDraft:          pr.IsDraft,
		HTMLURL:          pr.URL,
		AuthorLogin:      pr.Author.Login,
		HeadBranch:       pr.HeadRefName,
		HeadSHA:          pr.HeadRefOid,
		BaseBranch:       pr.BaseRefName,
		HasConflicts:     pr.Mergeable == "CONFLICTING",
		Mergeable:        strings.ToLower(pr.Mergeable),
		ReviewDecision:   strings.ToLower(pr.ReviewDecision),
		ThreadCount:      pr.ReviewThreads.TotalCount,
		UnresolvedCapped: pr.ReviewThreads.PageInfo.HasNextPage,
		CommentCount:     pr.Comments.TotalCount,
		ReviewCount:      pr.Reviews.TotalCount,
		Checks:           model.PRChecks{State: "none", Failures: []model.PRCheck{}},
		UpdatedAt:        pr.UpdatedAt,
	}
	for _, t := range pr.ReviewThreads.Nodes {
		if !t.IsResolved {
			s.UnresolvedCount++
		}
	}
	if pr.Rollup != nil {
		s.Checks = mapChecks(&pr.Rollup.Contexts)
	}
	return s
}

func mapChecks(contexts *gqlContexts) model.PRChecks {
	counts := map[string]int{}
	total := 0
	for _, n := range slices.Concat(contexts.CheckRunCounts, contexts.StatusCounts) {
		counts[checkResult(n.State)] += n.Count
		total += n.Count
	}
	c := model.PRChecks{
		State: "none", Total: total, Failures: []model.PRCheck{},
		Passed: counts[model.CheckPassed], Failed: counts[model.CheckFailed],
		Pending: counts[model.CheckPending], Skipped: counts[model.CheckSkipped],
	}
	for _, n := range contexts.Nodes {
		check, ok := n.check()
		if !ok {
			continue
		}
		c.Runs = append(c.Runs, check)
		if len(c.Failures) < maxFailures && check.Result == model.CheckFailed {
			c.Failures = append(c.Failures, check)
		}
	}
	switch {
	case c.Failed > 0:
		c.State = "failure"
	case c.Pending > 0:
		c.State = "pending"
	case c.Total > 0:
		c.State = "success"
	}
	return c
}

// check maps n; ok is false for the empty node GitHub sends in place of one the viewer can't see.
func (n gqlCheck) check() (check model.PRCheck, ok bool) {
	name, state, url := n.Name, cmp.Or(n.Conclusion, n.Status), n.DetailsURL
	if n.Context != "" {
		name, state, url = n.Context, n.State, n.TargetURL
	}
	// Whoever posts a check picks its URL, and it becomes a link: "javascript:" would run in the app.
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		url = ""
	}
	return model.PRCheck{Name: name, Result: checkResult(state), State: strings.ToLower(state), URL: url}, name != ""
}

// checkResult says what a check run's or commit status's state counts as.
func checkResult(state string) string {
	switch state {
	case "SUCCESS":
		return model.CheckPassed
	case "SKIPPED", "NEUTRAL":
		return model.CheckSkipped
	case "FAILURE", "ERROR", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE":
		return model.CheckFailed
	default:
		return model.CheckPending
	}
}

// pick returns the pull request that branch of r is the head of.
func (r *gqlHeadRepository) pick(branch string) (model.PRID, bool) {
	var best *gqlHeadPR
	for _, pr := range slices.Concat(r.Ref.Open.Nodes, r.Ref.Recent.Nodes, r.PullRequests.Nodes, r.Parent.PullRequests.Nodes) {
		if pr.HeadRefName == branch && r.owns(&pr) && (best == nil || pr.before(best)) {
			best = &pr
		}
	}
	if best == nil {
		return model.PRID{}, false
	}
	return model.PRID{Owner: best.Repository.Owner.Login, Repo: best.Repository.Name, Number: best.Number}, true
}

// owns reports whether pr is r's own: its head is in r, and it is not one that someone opened in their fork to
// pull r's branch into it.
func (r *gqlHeadRepository) owns(pr *gqlHeadPR) bool {
	if pr.HeadRepository == nil || !strings.EqualFold(pr.HeadRepository.NameWithOwner, r.NameWithOwner) {
		return false
	}
	if pr.State != "OPEN" && pr.HeadRefName == r.DefaultBranchRef.Name {
		return false
	}
	base := pr.Repository.NameWithOwner
	return !pr.Repository.IsFork || strings.EqualFold(base, r.NameWithOwner) || strings.EqualFold(base, r.Parent.NameWithOwner)
}

// before orders open pull requests first, then the newest.
func (pr *gqlHeadPR) before(other *gqlHeadPR) bool {
	if open := pr.State == "OPEN"; open != (other.State == "OPEN") {
		return open
	}
	return pr.CreatedAt > other.CreatedAt
}
