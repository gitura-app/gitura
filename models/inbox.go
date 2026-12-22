package models

import (
	"time"

	"go.laravel.com/db"

	"app/internal/model"
)

// InboxItem is a decision an agent or script asked its user for. Key, when set, names the item across
// re-posts: at most one item per user and key is not done.
type InboxItem struct {
	ID             string                            `json:"id" db:",uuid"`
	UserID         int64                             `json:"user_id"`
	Key            string                            `json:"key"`
	Source         string                            `json:"source"`
	Title          string                            `json:"title"`
	Summary        string                            `json:"summary"`
	BodyMD         string                            `json:"body_md" db:"body_md"`
	Links          db.JSON[[]model.InboxLink]        `json:"links"`
	Repo           string                            `json:"repo"`
	Session        *db.JSON[model.InboxSession]      `json:"session"`
	Actions        db.JSON[[]model.InboxAction]      `json:"actions"`
	AllowReply     bool                              `json:"allow_reply"`
	ReplyCommand   *db.JSON[model.InboxReplyCommand] `json:"reply_command"`
	DoneOnResponse bool                              `json:"done_on_response"`
	// ReplyClient is the OAuth client of the bridge that keeps the item's reply command on its own machine,
	// and ReplyHost that client's name; "" when the item has no such command.
	ReplyClient string    `json:"reply_client"`
	ReplyHost   string    `json:"reply_host"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// InboxEvent is one entry of the inbox's log across a user's items: posts, responses, reply command results
// and status changes. Agents wait on it, by ID.
type InboxEvent struct {
	ID        int64                `json:"seq"`
	UserID    int64                `json:"user_id"`
	ItemID    string               `json:"item_id"`
	Kind      string               `json:"kind"`
	Data      db.JSON[InboxDetail] `json:"data"`
	CreatedAt time.Time            `json:"created_at"`
}

// InboxDetail is what an inbox event records beyond its kind.
type InboxDetail struct {
	ActionID    string `json:"action_id,omitempty"`
	ActionLabel string `json:"action_label,omitempty"`
	Text        string `json:"text,omitempty"`
	Message     string `json:"message,omitempty"`
	ExitCode    int    `json:"exit_code,omitempty"`
	Error       string `json:"error,omitempty"`
	Output      string `json:"output,omitempty"`
}

// InboxReply is a response waiting for the bridge that keeps its item's reply command: the bridge's OAuth
// client takes it, marks it started, runs the command on its machine and reports back, which deletes it.
// Stopping is the user asking the bridge to stop a started run.
type InboxReply struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	ItemID    string     `json:"item_id"`
	ClientID  string     `json:"client_id"`
	Message   string     `json:"message"`
	StartedAt *time.Time `json:"started_at"`
	Stopping  bool       `json:"stopping"`
	CreatedAt time.Time  `json:"created_at"`
}

// TableName names InboxReply's table.
func (InboxReply) TableName() string { return "inbox_replies" }
