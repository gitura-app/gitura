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
	"gitura/internal/model"
)

// Post states in guide_post.
const (
	postSending   = "sending"
	postUncertain = "uncertain"
	postUnknown   = "unknown"
	postPosted    = "posted"
)

// PostClaimTTL is how long a post holds its claim since its last write; one older belongs to a window that
// quit or crashed mid-send, so another may take it over. A send must finish well within it.
const PostClaimTTL = 2 * time.Minute

// PostAttempt is one request sent to post a review on a PR, kept so a retry can look for it on GitHub
// before sending another. Token is the claim it was sent under; Unknown marks one that got no answer to
// go by, so it may have posted though no lookup finds it.
type PostAttempt struct {
	StartedAt time.Time `json:"started_at"`
	Event     string    `json:"event"`
	Body      string    `json:"body"`
	CommitID  string    `json:"commit_id"`
	Token     string    `json:"token,omitempty"`
	Unknown   bool      `json:"unknown,omitempty"`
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
// earlier attempts that may have reached GitHub, oldest first, and whether one of them ended with no
// answer to go by, so it may have posted even when a lookup can't find it. The caller ends the claim
// with EndPost.
func (s *Store) ClaimPost(ctx context.Context, id, pr string) (token string, prior []PostAttempt, unknown bool, err error) {
	token = uuid.NewString()
	err = s.updatePost(ctx, id, pr, func(_ *db.Queries, p *postRow) error {
		switch {
		case p.state == postPosted:
			return fmt.Errorf("validation: this review already posted to %s: %s", pr, p.url)
		case p.state == postSending && s.now().Sub(p.updated) < PostClaimTTL:
			return fmt.Errorf("validation: a post to %s is already in progress", pr)
		}
		// A claim left sending belongs to a window that quit: unknown if it got as far as sending.
		if p.state == postSending {
			p.markUnknown(p.token)
		}
		unknown = p.unknown()
		prior, p.state, p.token = p.attempts, postSending, token
		return nil
	})
	return token, prior, unknown, err
}

// AddPostAttempt records a request about to be sent under the claim token holds on pr, renewing it. It
// refuses when another window took the claim over, which may have posted already, and, by CheckPost, when
// verdict (the summary's, before an author's approval becomes a comment) or a.CommitID no longer match the
// review's stops: another window may have changed a verdict since the post was checked.
func (s *Store) AddPostAttempt(ctx context.Context, id, pr, token, verdict string, a PostAttempt) error {
	return s.updatePost(ctx, id, pr, func(q *db.Queries, p *postRow) error {
		if err := p.owned(pr, token); err != nil {
			return err
		}
		stops, err := stops(ctx, q, id)
		if err != nil {
			return err
		}
		shas, err := reviewedSHAs(ctx, q, id)
		if err != nil {
			return err
		}
		if err := CheckPost(stops, shas, pr, verdict, a.CommitID); err != nil {
			return err
		}
		a.Token = token
		p.attempts = append(p.attempts, a)
		return nil
	})
}

var verdictRank = map[string]int{"approve": 1, "comment": 2, "request_changes": 3}

// CheckPost refuses posting verdict (APPROVE, COMMENT or REQUEST_CHANGES) on PR ref at head unless it is
// the strongest of approve < comment < request_changes among the stops on that PR, and every decided one
// was given at head; head "" skips that second check, for when the head isn't known yet.
func CheckPost(stops []model.GuideStop, shas map[string]string, ref, verdict, head string) error {
	owner, repo, number, err := ParsePRRef(ref)
	if err != nil {
		return err
	}
	if strongest(stops, owner, repo, number) != verdict {
		return fmt.Errorf("validation: the verdicts for %s changed; review the summary again", ref)
	}
	if title := staleStop(stops, shas, owner, repo, number, head); head != "" && title != "" {
		return fmt.Errorf("validation: %s changed since your verdict on %q; refresh the PR on that stop, check its files, then choose its verdict again (pick another and back)", ref, title)
	}
	return nil
}

func strongest(stops []model.GuideStop, owner, repo string, number int) string {
	best := ""
	for _, st := range stops {
		if verdictRank[st.Verdict] > verdictRank[best] && onPR(st.PR, owner, repo, number) {
			best = st.Verdict
		}
	}
	return strings.ToUpper(best)
}

// staleStop returns the title of a decided stop on the PR whose verdict was given at another head, or "".
// One given at no known head, like results a shared tour carried, counts too.
func staleStop(stops []model.GuideStop, shas map[string]string, owner, repo string, number int, head string) string {
	for _, st := range stops {
		if st.Verdict != "" && st.Verdict != "skip" && onPR(st.PR, owner, repo, number) && shas[st.ID] != head {
			return st.Title
		}
	}
	return ""
}

// onPR reports whether ref names owner/repo#number; GitHub matches owner and repo regardless of case.
func onPR(ref, owner, repo string, number int) bool {
	o, r, n, err := ParsePRRef(ref)
	return err == nil && strings.EqualFold(o, owner) && strings.EqualFold(r, repo) && n == number
}

// EndPost ends the claim token holds on pr without a post, so the next claim looks for its attempts
// first. unknown marks the attempts sent under it as ones that may have posted though no lookup finds
// them; an earlier such attempt stays unknown until a post is confirmed.
func (s *Store) EndPost(ctx context.Context, id, pr, token string, unknown bool) error {
	return s.updatePost(ctx, id, pr, func(_ *db.Queries, p *postRow) error {
		if err := p.owned(pr, token); err != nil {
			return err
		}
		if unknown {
			p.markUnknown(token)
		}
		p.state = postUncertain
		if p.unknown() {
			p.state = postUnknown
		}
		return nil
	})
}

// CompletePost ends the claim token holds on pr as posted at url, and logs it as published in the same
// transaction, so a restart can't leave the post refused as done yet missing from the review. An empty token
// records a post GitHub confirmed whoever holds the claim now, unless it is recorded already.
func (s *Store) CompletePost(ctx context.Context, id, pr, token, url string) error {
	recorded := false
	err := s.updatePost(ctx, id, pr, func(q *db.Queries, p *postRow) error {
		if token == "" && p.state == postPosted {
			recorded = true
			return nil
		}
		if err := p.owned(pr, token); token != "" && err != nil {
			return err
		}
		p.state, p.url = postPosted, url
		if _, err := appendEvent(ctx, q, id, "", KindPublished, map[string]any{"urls": []string{url}}, s.stamp()); err != nil {
			return err
		}
		return q.TouchGuideReview(ctx, db.TouchGuideReviewParams{UpdatedAt: s.stamp(), ID: id})
	})
	if err == nil && !recorded {
		s.changed(id)
	}
	return err
}

func (p *postRow) markUnknown(token string) {
	for i := range p.attempts {
		if p.attempts[i].Token == token {
			p.attempts[i].Unknown = true
		}
	}
}

func (p *postRow) unknown() bool {
	for _, a := range p.attempts {
		if a.Unknown {
			return true
		}
	}
	return false
}

func (p *postRow) owned(pr, token string) error {
	if p.state != postSending || p.token != token {
		return fmt.Errorf("conflict: another window took over the post to %s", pr)
	}
	return nil
}

// updatePost applies fn to review id's post row for pr (compared lowercased) in one transaction.
func (s *Store) updatePost(ctx context.Context, id, pr string, fn func(*db.Queries, *postRow) error) error {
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
	if err := fn(q, &p); err != nil {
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
	// Rows saved before attempts carried their own flag keep their unknown outcome.
	if p.state == postUnknown && !p.unknown() {
		for i := range p.attempts {
			p.attempts[i].Unknown = true
		}
	}
	p.updated, err = time.Parse(timeLayout, r.UpdatedAt)
	return p, err
}
