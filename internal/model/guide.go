package model

// GuideTour is a guided review as an agent defines it or a tour.json file holds it.
// Stop verdicts, comments and Messages are only set on a tour saved with its results.
type GuideTour struct {
	Version  int            `json:"version"`
	Title    string         `json:"title"`
	IntroMD  string         `json:"intro_md,omitempty"`
	OutroMD  string         `json:"outro_md,omitempty"`
	Stops    []GuideStop    `json:"stops"`
	Messages []GuideMessage `json:"messages,omitempty"`
}

// GuideStop is one place a guided review walks the reviewer to: a PR or a local checkout's changes,
// optionally narrowed to files and line ranges, with the agent's notes and questions.
type GuideStop struct {
	// ID is unique within its review and chosen by whoever wrote the tour.
	ID    string `json:"id"`
	Title string `json:"title"`
	// Group names the track the stop belongs to, e.g. one merge order of a stacked series.
	Group string `json:"group,omitempty"`
	// Risk is "", "low", "medium" or "high".
	Risk string `json:"risk,omitempty"`
	// PR is "owner/repo#123" or a GitHub pull request URL; exactly one of PR and Local is set.
	PR        string            `json:"pr,omitempty"`
	Local     *GuideLocalTarget `json:"local,omitempty"`
	Focus     []GuideFocus      `json:"focus,omitempty"`
	NotesMD   string            `json:"notes_md,omitempty"`
	Questions []string          `json:"questions,omitempty"`
	// Verdict is "", "approve", "comment", "request_changes" or "skip".
	Verdict string `json:"verdict,omitempty"`
	Comment string `json:"comment,omitempty"`
}

// GuideLocalTarget is a local checkout's uncommitted and unpushed changes. Repo ("owner/repo") keeps a
// shared tour portable: the checkout is looked up on the reviewer's machine when Path is absent or missing.
type GuideLocalTarget struct {
	Repo string `json:"repo,omitempty"`
	Path string `json:"path,omitempty"`
	// Base is "merge-base" (default) or "HEAD", as StartLocalReview takes it.
	Base string `json:"base,omitempty"`
}

// GuideFocus points a stop at a file and, optionally, a line range on one side of its diff.
type GuideFocus struct {
	Path string `json:"path"`
	// Side is "RIGHT" (new file, default) or "LEFT" (old file).
	Side      string `json:"side,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
}

// GuideMessage is one entry of a stop's conversation between the reviewer and the agent.
type GuideMessage struct {
	Seq    int64  `json:"seq"`
	StopID string `json:"stop_id,omitempty"`
	// Author is "user" or "agent".
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

// GuideReview is a stored guided review with the reviewer's progress.
type GuideReview struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	IntroMD string `json:"intro_md"`
	OutroMD string `json:"outro_md"`
	// Status is "open" or "finished".
	Status string `json:"status"`
	// Agent is true once an agent created or connected to the review, so replies can come back.
	Agent     bool           `json:"agent"`
	Stops     []GuideStop    `json:"stops"`
	Messages  []GuideMessage `json:"messages"`
	Published []string       `json:"published"`
	LastSeq   int64          `json:"last_seq"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
}

// GuideReviewSummary is one row of the guided review list.
type GuideReviewSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Agent     bool   `json:"agent"`
	Stops     int    `json:"stops"`
	Decided   int    `json:"decided"`
	UpdatedAt string `json:"updated_at"`
}

// GuideInlineComment is a diff comment the reviewer left while at a stop, reported to the agent.
type GuideInlineComment struct {
	Path      string `json:"path"`
	Side      string `json:"side,omitempty"`
	Line      int    `json:"line"`
	StartLine int    `json:"start_line,omitempty"`
	Body      string `json:"body"`
}

// GuidePublishChoice asks FinishGuide to post one PR's verdicts to GitHub as a review.
type GuidePublishChoice struct {
	PR string `json:"pr"`
	// Verdict is "APPROVE", "COMMENT" or "REQUEST_CHANGES".
	Verdict string `json:"verdict"`
	Body    string `json:"body"`
}

// GuideUpdate is the payload of the "guide:updated" event.
type GuideUpdate struct {
	ReviewID string `json:"review_id"`
}
