package proposal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/agentstore"
	"app/internal/guide"
	imodel "app/internal/model"
	"app/models"
)

const (
	maxDrafts = 50
	maxSource = 300
	maxNote   = 8 << 10
	// maxBodyChars is GitHub's limit on a comment.
	maxBodyChars = 65536
	// maxPR is the width of the column holding a pull request's key.
	maxPR = 255
)

// Propose records drafts, an agent's replies to review threads of pr, for the user to post, edit or discard;
// source says who drafted them. A draft for a thread whose proposal is open replaces that proposal's content.
// All are recorded or, when one is refused, none. It returns the proposals in the drafts' order and the seq of
// the last event it logged.
func (s *Store) Propose(ctx context.Context, source string, pr imodel.PRID, drafts []imodel.ReplyDraft) ([]imodel.ReplyProposal, int64, error) {
	source = strings.TrimSpace(source)
	pr, err := normalizePR(pr)
	if err == nil {
		err = s.checkBatch(source, drafts)
	}
	if err != nil {
		return nil, 0, err
	}
	if ctx, err = s.pin(ctx); err != nil {
		return nil, 0, err
	}
	var rows []models.ReplyProposal
	var seq int64
	for range txAttempts {
		err = db.TransactionWithAttempts(ctx, txAttempts, func(ctx context.Context) error {
			var err error
			rows, seq, err = s.propose(ctx, source, pr, drafts)
			return err
		})
		// Two batches adding a thread's first proposal both find none; the loser then revises the winner's.
		if !db.IsUniqueViolation(err) {
			break
		}
	}
	if err != nil {
		return nil, 0, err
	}
	s.changed(pr)
	if !s.following.Load() {
		s.notice(pr, source, len(rows))
	}
	return toProposals(rows), seq, nil
}

func normalizePR(pr imodel.PRID) (imodel.PRID, error) {
	owner, repo, number, err := guide.ParsePRRef(pr.String())
	if err != nil {
		return pr, err
	}
	if number > math.MaxInt32 || len(pr.String()) > maxPR {
		return pr, fmt.Errorf("validation: %s/%s#%d is not a GitHub pull request", owner, repo, number)
	}
	return imodel.PRID{Owner: owner, Repo: repo, Number: number}, nil
}

func (s *Store) checkBatch(source string, drafts []imodel.ReplyDraft) error {
	if source == "" {
		return errors.New("validation: source is required")
	}
	if err := agentstore.CheckLen("source", source, maxSource); err != nil {
		return err
	}
	if len(drafts) == 0 || len(drafts) > maxDrafts {
		return fmt.Errorf("validation: give 1 to %d replies, not %d", maxDrafts, len(drafts))
	}
	seen := map[int64]bool{}
	for i, d := range drafts {
		if d.ThreadID <= 0 {
			return fmt.Errorf("validation: replies[%d].thread_id must be the ID of the thread's first comment", i)
		}
		if seen[d.ThreadID] {
			return fmt.Errorf("validation: replies[%d] is a second reply to thread %d", i, d.ThreadID)
		}
		seen[d.ThreadID] = true
		if err := errors.Join(s.checkBody(fmt.Sprintf("replies[%d].body", i), d.Body), agentstore.CheckLen(fmt.Sprintf("replies[%d].note", i), d.Note, maxNote)); err != nil {
			return err
		}
	}
	return nil
}

// checkBody refuses a reply body, named name in the error, that GitHub or the user's limits would.
func (s *Store) checkBody(name, body string) error {
	if strings.TrimSpace(body) == "" {
		return fmt.Errorf("validation: %s is required", name)
	}
	if err := agentstore.CheckLen(name, body, maxBodyChars*utf8.UTFMax); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(body); n > maxBodyChars {
		return fmt.Errorf("validation: %s is %d characters, over GitHub's limit of %d", name, n, maxBodyChars)
	}
	return s.Limits.CheckBytes(name, len(body))
}

func (s *Store) propose(ctx context.Context, source string, pr imodel.PRID, drafts []imodel.ReplyDraft) ([]models.ReplyProposal, int64, error) {
	live, err := s.liveOn(ctx, pr, drafts)
	if err != nil {
		return nil, 0, err
	}
	unsure, err := s.unsure(ctx, pr)
	if err != nil {
		return nil, 0, err
	}
	open, err := s.proposals(ctx).WhereIn("status", liveStatuses).Count(ctx)
	if err == nil {
		err = s.Limits.CheckRoom(open, len(drafts)-len(live), "reply proposals that aren't finished", "Post or discard some first.")
	}
	if err != nil {
		return nil, 0, err
	}
	now := agentstore.Stamp(s.now())
	rows := make([]models.ReplyProposal, len(drafts))
	var seq int64
	for i, d := range drafts {
		kind := KindRevised
		row, ok := live[d.ThreadID]
		if !ok {
			kind = KindProposed
			row = models.ReplyProposal{UserID: s.user, Account: s.account(ctx), Owner: pr.Owner, Repo: pr.Repo, Number: pr.Number, PR: pr.Key(), ThreadID: d.ThreadID}
		}
		if !slices.Contains(unsure, d.ThreadID) {
			row.Error = ""
		}
		if rows[i], err = s.put(ctx, row, source, d, now); err != nil {
			return nil, 0, err
		}
		if seq, err = s.appendEvent(ctx, rows[i], models.ReplyProposalEvent{Kind: kind}, now); err != nil {
			return nil, 0, err
		}
	}
	return rows, seq, nil
}

// liveOn returns the unfinished proposals on the drafts' threads by thread, locked; it refuses one being posted.
func (s *Store) liveOn(ctx context.Context, pr imodel.PRID, drafts []imodel.ReplyDraft) (map[int64]models.ReplyProposal, error) {
	threads := make([]int64, len(drafts))
	for i, d := range drafts {
		threads[i] = d.ThreadID
	}
	rows, err := s.proposals(ctx).WhereEq("pr", pr.Key()).WhereIn("status", liveStatuses).WhereIn("thread_id", threads).
		OrderBy("id").LockForUpdate().Get(ctx)
	if err != nil {
		return nil, err
	}
	live := make(map[int64]models.ReplyProposal, len(rows))
	for _, r := range rows {
		if s.claimed(r) {
			return nil, fmt.Errorf("conflict: the reply to thread %d is being posted", r.ThreadID)
		}
		live[r.ThreadID] = r
	}
	return live, nil
}

// unsure returns the threads of pr with a post that may have reached GitHub: a revision there keeps saying why.
func (s *Store) unsure(ctx context.Context, pr imodel.PRID) ([]int64, error) {
	return s.allAttempts(ctx).WhereEq("pr", pr.Key()).Distinct().Pluck[int64](ctx, "thread_id")
}

// put saves draft d from source as the content of row, open again: a new row when it has no ID yet.
func (s *Store) put(ctx context.Context, row models.ReplyProposal, source string, d imodel.ReplyDraft, now time.Time) (models.ReplyProposal, error) {
	row.Source, row.Body, row.Note, row.Resolve = source, d.Body, d.Note, d.Resolve
	row.Status, row.ClaimToken, row.ClaimedAt = StatusOpen, "", nil
	row.CreatedAt, row.UpdatedAt = now, now
	if row.ID == "" {
		return row, model.Create(ctx, &row)
	}
	_, err := s.proposals(ctx).WhereEq("id", row.ID).Update(ctx, db.Values{
		"source": row.Source, "body": row.Body, "note": row.Note, "resolve": row.Resolve, "error": row.Error,
		"status": row.Status, "claim_token": "", "claimed_at": nil, "created_at": now, "updated_at": now,
	})
	return row, err
}
