package model

// PRStatusQuery asks for the status of pull requests, by name or by the branch they come from.
type PRStatusQuery struct {
	PRs   []PRID   `json:"prs"`
	Heads []PRHead `json:"heads"`
	// Watch has the "pr:updated" event report their changes for the next 10 minutes; ask again sooner to keep it up.
	Watch bool `json:"watch"`
}

// PRStatusResult answers a PRStatusQuery in its order, with null for a pull request that doesn't exist or that the
// user can't see.
type PRStatusResult struct {
	PRs   []*PRStatus `json:"prs"`
	Heads []*PRStatus `json:"heads"`
	// Error says why some are missing, "" when all could be read.
	Error string `json:"error,omitempty"`
}

// PRUpdate is the "pr:updated" event's payload: a watched pull request changed to Status.
type PRUpdate struct {
	Owner  string   `json:"owner"`
	Repo   string   `json:"repo"`
	Number int      `json:"number"`
	Status PRStatus `json:"status"`
}

// PostedProposal answers posting a reply proposal. Warning says what else was asked but failed, "" when nothing.
type PostedProposal struct {
	Proposal ReplyProposal `json:"proposal"`
	Warning  string        `json:"warning,omitempty"`
}
