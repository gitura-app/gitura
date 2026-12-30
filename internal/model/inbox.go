package model

// InboxLink is a link shown on an inbox item.
type InboxLink struct {
	Label string `json:"label" jsonschema:"link text"`
	URL   string `json:"url" jsonschema:"http or https URL"`
}

// InboxAction is a button on an inbox item that answers it.
type InboxAction struct {
	ID      string `json:"id" jsonschema:"unique within the item: 1-64 letters, digits, dot, underscore or dash, e.g. approve"`
	Label   string `json:"label" jsonschema:"button text, e.g. Send reply"`
	Message string `json:"message,omitempty" jsonschema:"what clicking it tells you, sent with the response, e.g. Send the draft as written"`
	Style   string `json:"style,omitempty" jsonschema:"default, primary or danger; default default"`
}

// InboxReplyCommand is the command gitura runs, as argv with no shell, when the user responds to an item.
// The response is written to its stdin as plain text.
type InboxReplyCommand struct {
	Argv []string `json:"argv" jsonschema:"program and arguments, run without a shell, e.g. [\"t3\",\"thread\",\"send\",\"<threadId>\",\"-\"]"`
	Cwd  string   `json:"cwd,omitempty" jsonschema:"absolute working directory; default the app's"`
}

// InboxSession is the agent session that asks, so a program can link back to it.
type InboxSession struct {
	App string `json:"app" jsonschema:"program the session runs in: 1-64 letters, digits, dot, underscore or dash, e.g. t3, pi or claude"`
	ID  string `json:"id" jsonschema:"the session's id in that program, one line, at most 300 bytes"`
	URL string `json:"url,omitempty" jsonschema:"http or https URL that opens the session; the item links to it"`
}

// InboxPost is an item as an agent or script posts it.
type InboxPost struct {
	Key    string `json:"key,omitempty" jsonschema:"stable name across runs; posting a key whose item is not done updates that item instead of adding one"`
	Source string `json:"source" jsonschema:"who asks, e.g. Support ticket sweep; the inbox groups by it"`
	Title  string `json:"title" jsonschema:"the decision needed, one line"`
	// Summary is the list's description line; without it the list shows the start of the body.
	Summary string      `json:"summary,omitempty" jsonschema:"one line shown under the title in the list, e.g. what a draft says; default the start of body_md"`
	BodyMD  string      `json:"body_md,omitempty" jsonschema:"markdown: the full context and any draft, readable end to end"`
	Links   []InboxLink `json:"links,omitempty"`
	// Repo and Session say where the item came from; posting its key again without them clears them.
	Repo    string        `json:"repo,omitempty" jsonschema:"GitHub repository the decision is about, as owner/repo, e.g. acme/api"`
	Session *InboxSession `json:"session,omitempty" jsonschema:"the agent session that asks, usually yours, so the user can get back to it"`
	// Actions are the buttons; none leaves only the reply box and Dismiss.
	Actions []InboxAction `json:"actions,omitempty" jsonschema:"buttons that answer the item, in order"`
	// AllowReply defaults to true.
	AllowReply   *bool              `json:"allow_reply,omitempty" jsonschema:"show a free-text reply box; default true"`
	ReplyCommand *InboxReplyCommand `json:"reply_command,omitempty" jsonschema:"command gitura runs with the response on stdin; omit to have agents pull responses with wait_for_inbox_events"`
	// DoneOnResponse marks the item done, not actioned, once a response reaches the agent.
	DoneOnResponse bool `json:"done_on_response,omitempty" jsonschema:"true when the response settles the item, so you won't close it yourself, e.g. a fire-and-forget reply command; default false"`
}

// InboxEvent is one entry of an inbox item's log.
type InboxEvent struct {
	Seq    int64  `json:"seq"`
	ItemID string `json:"item_id"`
	// Kind is posted, reposted, message, response, command, closed or dismissed.
	Kind string `json:"kind" jsonschema:"posted, reposted, message, response, command, closed or dismissed"`
	// ActionID and ActionLabel are the button a response used, "" for a reply alone.
	ActionID    string `json:"action_id,omitempty"`
	ActionLabel string `json:"action_label,omitempty"`
	// Text is an agent message's markdown, a response's free text or a close's note.
	Text string `json:"text,omitempty"`
	// Message is the plain text a response sends to the agent: on the reply command's stdin, or for pulling.
	Message string `json:"message,omitempty"`
	// ExitCode and Error are a command event's result; Error is "" on success.
	ExitCode int    `json:"exit_code,omitempty"`
	Error    string `json:"error,omitempty"`
	// Output is the end of a command's stdout, kept when it ran on an agent's machine, where no run panel showed it.
	Output    string `json:"output,omitempty"`
	CreatedAt string `json:"created_at"`
}

// InboxItem is a decision an agent or script asked the user for.
type InboxItem struct {
	ID             string             `json:"id"`
	Key            string             `json:"key,omitempty"`
	Source         string             `json:"source"`
	Title          string             `json:"title"`
	Summary        string             `json:"summary,omitempty"`
	BodyMD         string             `json:"body_md"`
	Links          []InboxLink        `json:"links"`
	Repo           string             `json:"repo,omitempty" jsonschema:"GitHub repository the decision is about, as owner/repo"`
	Session        *InboxSession      `json:"session,omitempty" jsonschema:"the agent session that asks"`
	Actions        []InboxAction      `json:"actions"`
	AllowReply     bool               `json:"allow_reply"`
	ReplyCommand   *InboxReplyCommand `json:"reply_command,omitempty"`
	DoneOnResponse bool               `json:"done_on_response,omitempty"`
	// ReplyHost names the agent's machine that runs the item's reply command, when a bridge (`gitura mcp
	// --server`) keeps it there; the command itself never reaches the server.
	ReplyHost string `json:"reply_host,omitempty"`
	// ReplyState is where the latest response stands with that machine: queued (not collected yet), running
	// or stopping; "" when none is waiting. ReplyStartedAt is when it started running. Only Get fills them.
	ReplyState     string `json:"reply_state,omitempty" jsonschema:"queued, running or stopping"`
	ReplyStartedAt string `json:"reply_started_at,omitempty"`
	// Status is open, actioned (the response reached the agent) or done; CreatedAt moves to
	// the time of the agent's latest re-post or message.
	Status    string       `json:"status" jsonschema:"open, actioned or done"`
	CreatedAt string       `json:"created_at"`
	UpdatedAt string       `json:"updated_at"`
	Events    []InboxEvent `json:"events"`
}

// InboxUpdate is the "inbox:updated" event's payload; ItemID is "" when items were added or removed.
type InboxUpdate struct {
	ItemID string `json:"item_id"`
}
