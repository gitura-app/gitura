package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// PRID names one pull request.
type PRID struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

// String returns the "owner/repo#number" form GitHub links.
func (id PRID) String() string {
	return fmt.Sprintf("%s/%s#%d", id.Owner, id.Repo, id.Number)
}

// Key is String in lower case, for maps: GitHub ignores the case of owners and repositories.
func (id PRID) Key() string {
	return strings.ToLower(id.String())
}

// PRHead is a branch of a repository, the head a pull request may have.
type PRHead struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
}

// PRStatus is the compact state of a pull request, for lists and for noticing changes.
type PRStatus struct {
	PRID             `tstype:",extends"`
	Title            string   `json:"title"`
	State            string   `json:"state"` // "open", "closed" or "merged"
	IsDraft          bool     `json:"is_draft"`
	HTMLURL          string   `json:"html_url"`
	AuthorLogin      string   `json:"author_login"` // empty when the account was deleted
	HeadBranch       string   `json:"head_branch"`
	HeadSHA          string   `json:"head_sha"`
	BaseBranch       string   `json:"base_branch"`
	HasConflicts     bool     `json:"has_conflicts"`   // false while GitHub is still computing mergeability
	Mergeable        string   `json:"mergeable"`       // "mergeable", "conflicting" or "unknown"
	ReviewDecision   string   `json:"review_decision"` // "approved", "changes_requested", "review_required" or "" when no review is required
	ThreadCount      int      `json:"thread_count"`
	UnresolvedCount  int      `json:"unresolved_count"`
	UnresolvedCapped bool     `json:"unresolved_capped"` // more threads than were read, so UnresolvedCount may be low
	CommentCount     int      `json:"comment_count"`     // comments on the conversation, not in review threads
	ReviewCount      int      `json:"review_count"`      // submitted reviews; a reply in a thread counts as one
	Checks           PRChecks `json:"checks"`
	UpdatedAt        string   `json:"updated_at"` // RFC3339
}

// PRChecks sums up the check runs and commit statuses of a pull request's head commit.
type PRChecks struct {
	State    string    `json:"state"` // "success", "failure", "pending" or "none"
	Total    int       `json:"total"`
	Passed   int       `json:"passed"`
	Failed   int       `json:"failed"`
	Pending  int       `json:"pending"`
	Skipped  int       `json:"skipped"`  // skipped or neutral
	Failures []PRCheck `json:"failures"` // at most 20 of the failed ones
}

// PRCheck is one check run or commit status.
type PRCheck struct {
	Name  string `json:"name"`
	State string `json:"state"` // GitHub's conclusion in lower case, such as "failure" or "timed_out"
	URL   string `json:"url"`
}

// Version is a short hash of what a viewer would want to hear changed; UpdatedAt alone does not change it.
func (s *PRStatus) Version() string {
	failures := make([]string, len(s.Checks.Failures))
	for i, c := range s.Checks.Failures {
		failures[i] = c.Name + "\x00" + c.State
	}
	slices.Sort(failures)
	// UpdatedAt covers edited comments, which change no count. Mergeable is left out: it drops to "unknown" whenever the
	// base branch moves.
	sum := sha256.Sum256(fmt.Appendf(nil, "%q %q %t %q %q %q %q %t %q %d %d %t %d %d %q %d %d %d %d %d %q",
		s.UpdatedAt, s.State, s.IsDraft, s.HeadBranch, s.HeadSHA, s.BaseBranch, s.Title, s.HasConflicts, s.ReviewDecision,
		s.ThreadCount, s.UnresolvedCount, s.UnresolvedCapped, s.CommentCount, s.ReviewCount,
		s.Checks.State, s.Checks.Total, s.Checks.Passed, s.Checks.Failed, s.Checks.Pending, s.Checks.Skipped, failures))
	return hex.EncodeToString(sum[:8])
}
