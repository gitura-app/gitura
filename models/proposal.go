package models

import "time"

// ReplyProposal is a reply to a pull request's review thread that an agent drafted for its user to post. At
// most one per user, PR and thread is not finished (open or posting).
type ReplyProposal struct {
	ID     string `json:"id" db:",uuid"`
	UserID int64  `json:"user_id"`
	// Account is the GitHub login it was proposed to, in lower case; "" on a server, whose users have just one.
	Account string `json:"account"`
	Source  string `json:"source"`
	Owner   string `json:"owner"`
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
	// PR is the lowercased owner/repo#number rows are looked up by, as GitHub ignores the case of names.
	PR       string `json:"pr" db:"pr"`
	ThreadID int64  `json:"thread_id"`
	Body     string `json:"body"`
	Note     string `json:"note"`
	Resolve  bool   `json:"resolve"`
	Status   string `json:"status"`
	URL      string `json:"url" db:"url"`
	Error    string `json:"error"`
	// ClaimToken identifies who is posting the reply, and ClaimedAt is when they began; "" and nil when no one is.
	ClaimToken string     `json:"claim_token"`
	ClaimedAt  *time.Time `json:"claimed_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// ReplyAttempt is a reply sent, or about to be, to a review thread that may have reached GitHub, kept so the next
// post there can look for it before sending again. It belongs to the thread, not to the proposal it was sent for,
// so it outlives one that is discarded or withdrawn.
type ReplyAttempt struct {
	ID     int64 `json:"id"`
	UserID int64 `json:"user_id"`
	// Account and PR are as ReplyProposal's.
	Account  string `json:"account"`
	PR       string `json:"pr" db:"pr"`
	ThreadID int64  `json:"thread_id"`
	// ProposalID is the proposal it was sent for, which may be gone.
	ProposalID string    `json:"proposal_id"`
	Body       string    `json:"body"`
	StartedAt  time.Time `json:"started_at"`
}

// ReplyProposalEvent is one entry of the log across a user's reply proposals. Agents wait on it, by ID. Body is the
// text sent, on posted events only.
type ReplyProposalEvent struct {
	ID         int64     `json:"seq"`
	UserID     int64     `json:"user_id"`
	Account    string    `json:"account"`
	ProposalID string    `json:"proposal_id"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	Owner      string    `json:"owner"`
	Repo       string    `json:"repo"`
	Number     int       `json:"number"`
	ThreadID   int64     `json:"thread_id"`
	Body       string    `json:"body"`
	Error      string    `json:"error"`
	URL        string    `json:"url" db:"url"`
	CreatedAt  time.Time `json:"created_at"`
}
