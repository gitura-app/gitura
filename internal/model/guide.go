package model

// GuideTourFile is a guided review exported as a tour.json file.
type GuideTourFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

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
	ID    string `json:"id" jsonschema:"unique within the review: 1-64 letters, digits, dot, underscore or dash"`
	Title string `json:"title" jsonschema:"the behaviour that changes, in a few words"`
	// Group names the track the stop belongs to, e.g. one merge order of a stacked series.
	Group string `json:"group,omitempty" jsonschema:"track or chapter this stop belongs to, e.g. a merge order of a stacked series; stops are listed under their group"`
	// Risk is "", "low", "medium" or "high".
	Risk string `json:"risk,omitempty" jsonschema:"low, medium or high"`
	// PR is "owner/repo#123" or a GitHub pull request URL; exactly one of PR and Local is set.
	PR        string            `json:"pr,omitempty" jsonschema:"owner/repo#123 or a GitHub pull request URL; set exactly one of pr and local"`
	Local     *GuideLocalTarget `json:"local,omitempty" jsonschema:"a local checkout's changes instead of a PR"`
	Focus     []GuideFocus      `json:"focus,omitempty" jsonschema:"files and line ranges to show, most important first; empty shows the whole change"`
	NotesMD   string            `json:"notes_md,omitempty" jsonschema:"markdown: what behaves differently and why it matters, in a sentence or two, and any defect or test gap that could change the verdict; background goes inside <details><summary>…</summary>"`
	Questions []string          `json:"questions,omitempty" jsonschema:"at most 3 choices that are the reviewer's to make, each with the facts needed to answer it"`
	// Verdict is "", "approve", "comment", "request_changes" or "skip".
	Verdict string `json:"verdict,omitempty" jsonschema:"set by the reviewer; leave empty"`
	Comment string `json:"comment,omitempty" jsonschema:"set by the reviewer; leave empty"`
}

// GuideLocalTarget is a local checkout's uncommitted and unpushed changes. Repo ("owner/repo") keeps a
// shared tour portable: the checkout is looked up on the reviewer's machine when Path is absent or missing.
type GuideLocalTarget struct {
	Repo string `json:"repo,omitempty" jsonschema:"owner/repo of the checkout, so the tour works on other machines"`
	Path string `json:"path,omitempty" jsonschema:"absolute path of the checkout on this machine"`
	// Base is "merge-base" (default) or "HEAD", as StartLocalReview takes it.
	Base string `json:"base,omitempty" jsonschema:"merge-base (default: changes since the branch left its upstream) or HEAD (uncommitted changes only)"`
}

// GuideFocus points a stop at a file and, optionally, a line range on one side of its diff.
type GuideFocus struct {
	Path string `json:"path" jsonschema:"repository-relative file path"`
	// Side is "RIGHT" (new file, default) or "LEFT" (old file).
	Side      string `json:"side,omitempty" jsonschema:"RIGHT (new file, default) or LEFT (old file)"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"first line of the range on that side; omit for the whole file"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"last line of the range; defaults to start_line"`
}

// GuideMessage is one entry of a stop's conversation between the reviewer and the agent.
type GuideMessage struct {
	Seq    int64  `json:"seq"`
	StopID string `json:"stop_id,omitempty"`
	// Author is "user" or "agent".
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	// Imported marks a message a shared tour carried: history from whoever reviewed before, not a live request.
	Imported bool `json:"imported,omitempty"`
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
	Agent bool `json:"agent"`
	// Imported marks a review loaded from a tour file, whose local stops never open the paths it names.
	Imported  bool           `json:"imported,omitempty"`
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
	// Effective is the action the reviewer was shown GitHub would receive, which differs from Verdict on
	// their own PR; empty means Verdict.
	Effective string `json:"effective,omitempty"`
	Body      string `json:"body"`
	// Force posts even though an earlier attempt's outcome is unknown and no lookup found it: the reviewer
	// checked GitHub.
	Force bool `json:"force,omitempty"`
}

// GuideUpdate is the payload of the "guide:updated" event.
type GuideUpdate struct {
	ReviewID string `json:"review_id"`
}
