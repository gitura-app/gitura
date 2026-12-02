package guide

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitura/internal/db"
)

// Post states in guide_post.
const (
	postSending   = "sending"
	postUncertain = "uncertain"
	postPosted    = "posted"
)

// PostClaimTTL is how long a post holds its claim since its last write; one older belongs to a window that
// quit or crashed mid-send, so another may take it over. A send must finish well within it.
const PostClaimTTL = 2 * time.Minute

// PostAttempt is one request sent to post a review on a PR, kept so a retry can look for it on GitHub
// before sending another.
type PostAttempt struct {
	StartedAt time.Time `json:"started_at"`
	Event     string    `json:"event"`
	Body      string    `json:"body"`
	CommitID  string    `json:"commit_id"`
}

type postRow struct {
	token    string
	state    string
	attempts []PostAttempt
	url      string
	updated  time.Time
}

// ClaimPost claims review id's post to pr for the caller, across windows and restarts, returning the
// claim's token. It refuses a PR already posted to or being posted from elsewhere, and returns the
// earlier attempts that may have reached GitHub, oldest first. The caller ends the claim with EndPost.
func (s *Store) ClaimPost(ctx context.Context, id, pr string) (string, []PostAttempt, error) {
	var prior []PostAttempt
	token := uuid.NewString()
	err := s.updatePost(ctx, id, pr, func(p *postRow) error {
		switch {
		case p.state == postPosted:
			return fmt.Errorf("validation: this review already posted to %s: %s", pr, p.url)
		case p.state == postSending && s.now().Sub(p.updated) < PostClaimTTL:
			return fmt.Errorf("validation: a post to %s is already in progress", pr)
		}
		prior, p.state, p.token = p.attempts, postSending, token
		return nil
	})
	return token, prior, err
}

// AddPostAttempt records a request about to be sent under the claim token holds on pr, renewing it. It
// refuses when another window took the claim over, which may have posted already.
func (s *Store) AddPostAttempt(ctx context.Context, id, pr, token string, a PostAttempt) error {
	return s.updatePost(ctx, id, pr, func(p *postRow) error {
		if err := p.owned(pr, token); err != nil {
			return err
		}
		p.attempts = append(p.attempts, a)
		return nil
	})
}

// EndPost ends the claim token holds on pr: posted at url, or, when url is "", uncertain, so the next
// claim looks for its attempts first.
func (s *Store) EndPost(ctx context.Context, id, pr, token, url string) error {
	return s.updatePost(ctx, id, pr, func(p *postRow) error {
		if err := p.owned(pr, token); err != nil {
			return err
		}
		p.state, p.url = postUncertain, url
		if url != "" {
			p.state = postPosted
		}
		return nil
	})
}

func (p *postRow) owned(pr, token string) error {
	if p.state != postSending || p.token != token {
		return fmt.Errorf("conflict: another window took over the post to %s", pr)
	}
	return nil
}

// updatePost applies fn to review id's post row for pr (compared lowercased) in one transaction.
func (s *Store) updatePost(ctx context.Context, id, pr string, fn func(*postRow) error) error {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.q.WithTx(tx)
	key := strings.ToLower(pr)
	p, err := readPost(ctx, q, id, key)
	if err != nil {
		return err
	}
	if err := fn(&p); err != nil {
		return err
	}
	attempts, err := json.Marshal(p.attempts)
	if err != nil {
		return err
	}
	if err := q.SaveGuidePost(ctx, db.SaveGuidePostParams{
		ReviewID: id, PR: key, Token: p.token, State: p.state, Attempts: string(attempts), Url: p.url, UpdatedAt: s.stamp(),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func readPost(ctx context.Context, q *db.Queries, id, pr string) (postRow, error) {
	r, err := q.GetGuidePost(ctx, db.GetGuidePostParams{ReviewID: id, PR: pr})
	if errors.Is(err, sql.ErrNoRows) {
		return postRow{attempts: []PostAttempt{}}, nil
	}
	if err != nil {
		return postRow{}, err
	}
	p := postRow{token: r.Token, state: r.State, url: r.Url}
	if err := json.Unmarshal([]byte(r.Attempts), &p.attempts); err != nil {
		return postRow{}, err
	}
	p.updated, err = time.Parse(timeLayout, r.UpdatedAt)
	return p, err
}
