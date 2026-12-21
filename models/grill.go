package models

import (
	"time"

	"go.laravel.com/db"

	"app/internal/model"
)

// GrillSession is a design grill an agent started: it asks its user design questions and writes a design doc.
// HandledSeq is the last send the agent acknowledged and ListenUntil when its current wait lapses. UpdatedAt
// changes on edits only; TouchedAt on every write, an agent's listening too, for other windows to poll.
type GrillSession struct {
	ID          string                       `json:"id" db:",uuid"`
	UserID      int64                        `json:"user_id"`
	Topic       string                       `json:"topic"`
	Intent      string                       `json:"intent"`
	Doc         string                       `json:"doc"`
	Project     string                       `json:"project"`
	Status      string                       `json:"status"`
	Note        string                       `json:"note"`
	Settled     bool                         `json:"settled"`
	UseSubagent bool                         `json:"use_subagent"`
	Axes        db.JSON[[]model.GrillAxis]   `json:"axes"`
	Terms       db.JSON[[]model.GrillTerm]   `json:"terms"`
	Staged      db.JSON[[]model.GrillAction] `json:"staged"`
	Visual      db.JSON[GrillVisualMeta]     `json:"visual"`
	VisualHTML  string                       `json:"visual_html" db:"visual_html"`
	HandledSeq  int64                        `json:"handled_seq"`
	ListenUntil *time.Time                   `json:"listen_until"`
	CreatedAt   time.Time                    `json:"created_at"`
	UpdatedAt   time.Time                    `json:"updated_at"`
	TouchedAt   time.Time                    `json:"touched_at"`
}

// GrillVisualMeta is what a grill knows of its visual beside the HTML; zero before the first draw.
type GrillVisualMeta struct {
	Kind      string `json:"kind"`
	Version   int    `json:"version"`
	Note      string `json:"note"`
	OutOfDate bool   `json:"out_of_date"`
	Drawing   bool   `json:"drawing"`
}

// GrillQuestion is one of a grill's questions, in the order Position gives; Key is the ID the agent gave it.
type GrillQuestion struct {
	ID        int64                             `json:"id"`
	UserID    int64                             `json:"user_id"`
	SessionID string                            `json:"session_id"`
	Key       string                            `json:"key"`
	Position  int                               `json:"position"`
	Spec      db.JSON[model.GrillQuestionSpec]  `json:"spec"`
	Status    string                            `json:"status"`
	Answer    *db.JSON[model.GrillAnswer]       `json:"answer"`
	Updated   bool                              `json:"updated"`
	Explore   *db.JSON[[]model.GrillExploreRow] `json:"explore"`
	Exploring bool                              `json:"exploring"`
}

// GrillEvent is one entry of a grill's ordered log, by ID: the user's sends, which agents wait on, and discussion
// messages, whose Thread is a question's key or "" for the visual.
type GrillEvent struct {
	ID        int64                `json:"seq"`
	UserID    int64                `json:"user_id"`
	SessionID string               `json:"session_id"`
	Thread    string               `json:"thread"`
	Kind      string               `json:"kind"`
	Data      db.JSON[GrillDetail] `json:"data"`
	CreatedAt time.Time            `json:"created_at"`
}

// GrillDetail is what a grill event records beyond its kind: a send's actions, or a message's author and body.
type GrillDetail struct {
	Actions  []model.GrillAction `json:"actions,omitempty"`
	Subagent bool                `json:"subagent,omitempty"`
	Author   string              `json:"author,omitempty"`
	Body     string              `json:"body,omitempty"`
}
