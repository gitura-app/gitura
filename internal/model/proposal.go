package model

// ReplyDraft is a reply to a pull request's review thread as an agent proposes it.
type ReplyDraft struct {
	ThreadID int64  `json:"thread_id" jsonschema:"id of the review thread's first comment, the one the replies answer"`
	Body     string `json:"body" jsonschema:"markdown: the reply as it would be posted on GitHub, up to 65536 characters"`
	Note     string `json:"note,omitempty" jsonschema:"why you suggest this reply, e.g. the commit that fixes it; shown to the user only, never posted"`
	Resolve  bool   `json:"resolve,omitempty" jsonschema:"true to suggest resolving the thread once the reply is posted; default false"`
}

// ReplyProposal is a reply to a pull request's review thread that an agent drafted. Only the user posts it,
// edited or not, or discards it.
type ReplyProposal struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	// ThreadID is the ID of the thread's root comment.
	ThreadID int64 `json:"thread_id"`
	// Body is the reply's markdown: the agent's draft, or the user's text once they pressed Post.
	Body string `json:"body"`
	// Note is why the agent suggests the reply, for the user only.
	Note string `json:"note,omitempty"`
	// Resolve is whether posting the reply also resolves the thread.
	Resolve bool   `json:"resolve"`
	Status  string `json:"status" jsonschema:"open, posting, posted, discarded (by the user) or withdrawn (by an agent)"`
	// URL is the posted reply.
	URL string `json:"url,omitempty"`
	// Error is why the last post failed.
	Error string `json:"error,omitempty"`
	// CreatedAt moves to a revision's time.
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ProposalEvent is one entry of the reply proposals' log.
type ProposalEvent struct {
	Seq        int64  `json:"seq"`
	ProposalID string `json:"proposal_id"`
	Owner      string `json:"owner"`
	Repo       string `json:"repo"`
	Number     int    `json:"number"`
	ThreadID   int64  `json:"thread_id"`
	Kind       string `json:"kind" jsonschema:"proposed, revised, posted, failed, discarded or withdrawn"`
	// Body is the text the user sent, only on posted events.
	Body string `json:"body,omitempty" jsonschema:"the text the user sent, which they may have edited; only on posted events"`
	// Error is why a post failed.
	Error string `json:"error,omitempty"`
	// URL is the posted reply.
	URL       string `json:"url,omitempty"`
	CreatedAt string `json:"created_at"`
}

// ProposalUpdate is the "proposal:updated" event's payload: the pull request whose proposals changed, empty
// when unknown, as when rows were added or removed by another process.
type ProposalUpdate struct {
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}
