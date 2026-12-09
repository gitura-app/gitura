package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/db"

	"app/internal/model"
)

// GuideReview is a guided review an agent started or its user loaded from a tour.json file.
type GuideReview struct {
	ID      string `json:"id"`
	UserID  int64  `json:"user_id"`
	Title   string `json:"title"`
	IntroMD string `json:"intro_md" db:"intro_md"`
	OutroMD string `json:"outro_md" db:"outro_md"`
	Status  string `json:"status"`
	Agent   bool   `json:"agent"`
	// Imported marks a review loaded from a tour.json file, whose local paths someone else chose.
	Imported  bool      `json:"imported"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GuideStop is one of a review's stops, in Position order; Spec is the stop as the tour gave it.
type GuideStop struct {
	ID       int64                    `json:"id"`
	UserID   int64                    `json:"user_id"`
	ReviewID string                   `json:"review_id"`
	StopID   string                   `json:"stop_id"`
	Position int                      `json:"position"`
	Spec     db.JSON[model.GuideStop] `json:"spec"`
	Verdict  string                   `json:"verdict"`
	Comment  string                   `json:"comment"`
	// ReviewedSHA is the PR head the reviewer saw when recording the verdict; "" when unknown.
	ReviewedSHA string `json:"reviewed_sha" db:"reviewed_sha"`
}

// GuideEvent is one entry of a review's log of what the reviewer and agent did; agents wait on it, by ID.
type GuideEvent struct {
	ID        int64                    `json:"seq"`
	UserID    int64                    `json:"user_id"`
	ReviewID  string                   `json:"review_id"`
	StopID    string                   `json:"stop_id"`
	Kind      string                   `json:"kind"`
	Data      db.JSON[json.RawMessage] `json:"data"`
	CreatedAt time.Time                `json:"created_at"`
}

// GuidePost claims a review's post to one PR (its lowercased owner/repo#N) across windows and restarts:
// Token identifies the claim's holder, State is sending, uncertain, unknown or posted, and Attempts the
// requests sent, so a retry can look for an earlier one first.
type GuidePost struct {
	ID        int64                       `json:"id"`
	UserID    int64                       `json:"user_id"`
	ReviewID  string                      `json:"review_id"`
	PR        string                      `json:"pr" db:"pr"`
	Token     string                      `json:"token"`
	State     string                      `json:"state"`
	Attempts  db.JSON[[]GuidePostAttempt] `json:"attempts"`
	URL       string                      `json:"url" db:"url"`
	CreatedAt time.Time                   `json:"created_at"`
	UpdatedAt time.Time                   `json:"updated_at"`
}

// GuidePostAttempt is one request sent to post a review on a PR, kept so a retry can look for it on GitHub
// before sending another. Token is the claim it was sent under; Unknown marks one that got no answer to
// go by, so it may have posted though no lookup finds it.
type GuidePostAttempt struct {
	StartedAt time.Time `json:"started_at"`
	Event     string    `json:"event"`
	Body      string    `json:"body"`
	CommitID  string    `json:"commit_id"`
	Token     string    `json:"token,omitempty"`
	Unknown   bool      `json:"unknown,omitempty"`
}
