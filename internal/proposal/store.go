// Package proposal keeps the replies to pull request review threads that agents draft and the user posts, edits
// or discards: the store with its event log, and the claims that keep a reply from being posted twice.
package proposal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/agentstore"
	imodel "app/internal/model"
	"app/models"
)

// Proposal statuses.
const (
	StatusOpen      = "open"
	StatusPosting   = "posting"
	StatusPosted    = "posted"
	StatusDiscarded = "discarded"
	StatusWithdrawn = "withdrawn"
)

// liveStatuses are those of a proposal that is not finished.
var liveStatuses = []string{StatusOpen, StatusPosting}

// Event kinds in the proposals' log.
const (
	KindProposed  = "proposed"
	KindRevised   = "revised"
	KindPosted    = "posted"
	KindFailed    = "failed"
	KindDiscarded = "discarded"
	KindWithdrawn = "withdrawn"
)

const (
	// maxFinished is how many finished proposals a user keeps, with their events: older ones make room for new.
	maxFinished = 200
	// maxAttempts is how many posts of unknown outcome a user keeps, the newest.
	maxAttempts = 200
	// eventPage is how many log entries Events returns at once.
	eventPage = 50
)

// txAttempts is how often a write is tried: batches lock several rows and index gaps, so on MySQL writers racing
// on one pull request can deadlock, and the database then cancels all but one.
const txAttempts = 10

// ErrNotFound is returned for a proposal that does not exist.
var ErrNotFound = errors.New("notfound: no such reply proposal")

// Store keeps one user's reply proposals and wakes waiters when their log grows. Its methods take a context
// carrying the Laravel application (see laravel.App.Context).
type Store struct {
	user     int64
	now      func() time.Time
	watchers agentstore.Watchers

	// Account, when set, says which GitHub account is signed in, "" while unknown: the user sees and posts only what
	// was proposed to that one.
	Account func() string
	// OnChange, when set, is called after every change, outside any lock, with the pull request whose
	// proposals changed; it is empty when unknown.
	OnChange func(imodel.ProposalUpdate)
	// Limits caps the proposals not finished and the size of a body.
	Limits agentstore.Limits
	// OnNotice, when set, is called once for each batch of drafts an agent proposes, outside any lock.
	OnNotice func(imodel.Notice)
	// following is set by Follow, whose poll then reports every batch, this process's too.
	following atomic.Bool
}

// NewStore returns the reply proposal store of the user with ID user.
func NewStore(user int64) *Store {
	return &Store{user: user, now: time.Now}
}

type accountKey struct{}

// pinned returns ctx with account as the one the store works on.
func pinned(ctx context.Context, account string) context.Context {
	return context.WithValue(ctx, accountKey{}, account)
}

// pin is pinned to the account signed in, for a write: the sign-in can change halfway through one. It refuses while
// that account is unknown, as nobody would see what is stored then.
func (s *Store) pin(ctx context.Context) (context.Context, error) {
	account := s.account(ctx)
	if account == "" && s.Account != nil {
		return nil, errors.New("auth: not authenticated")
	}
	return pinned(ctx, account), nil
}

// account is the one pinned to ctx, else the one signed in now.
func (s *Store) account(ctx context.Context) string {
	if account, ok := ctx.Value(accountKey{}).(string); ok {
		return account
	}
	if s.Account == nil {
		return ""
	}
	return s.Account()
}

func (s *Store) proposals(ctx context.Context) *model.Builder[models.ReplyProposal] {
	return model.Query[models.ReplyProposal]().WhereEq("user_id", s.user).WhereEq("account", s.account(ctx))
}

// attempts are the posts on thread of the pull request with key pr that may have reached GitHub.
func (s *Store) attempts(ctx context.Context, pr string, thread int64) *model.Builder[models.ReplyAttempt] {
	return s.allAttempts(ctx).WhereEq("pr", pr).WhereEq("thread_id", thread)
}

func (s *Store) allAttempts(ctx context.Context) *model.Builder[models.ReplyAttempt] {
	return model.Query[models.ReplyAttempt]().WhereEq("user_id", s.user).WhereEq("account", s.account(ctx))
}

func (s *Store) events(ctx context.Context) *model.Builder[models.ReplyProposalEvent] {
	return s.everyEvent().WhereEq("account", s.account(ctx))
}

// everyEvent is the user's log across accounts.
func (s *Store) everyEvent() *model.Builder[models.ReplyProposalEvent] {
	return model.Query[models.ReplyProposalEvent]().WhereEq("user_id", s.user)
}

// Get returns a proposal.
func (s *Store) Get(ctx context.Context, id string) (imodel.ReplyProposal, error) {
	r, err := s.proposals(ctx).WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		err = ErrNotFound
	}
	if err != nil {
		return imodel.ReplyProposal{}, err
	}
	return toProposal(r), nil
}

// lockedRow returns proposal id, taking its row lock for the rest of the transaction.
// Write transactions take it first: a write logs an event and updates the row, and on MySQL the event's
// foreign-key check takes a shared lock on the row, which two writers deadlock upgrading.
func (s *Store) lockedRow(ctx context.Context, id string) (models.ReplyProposal, error) {
	r, err := s.proposals(ctx).WhereEq("id", id).LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return r, ErrNotFound
	}
	return r, err
}

// Filter narrows List; its zero value keeps everything.
type Filter struct {
	// PR keeps one pull request's proposals.
	PR *imodel.PRID
	// Status keeps the proposals with one of the Status* constants.
	Status string
}

// List returns the proposals f keeps, newest first; those proposed together are in their threads' order.
func (s *Store) List(ctx context.Context, f Filter) ([]imodel.ReplyProposal, error) {
	q := s.proposals(ctx)
	switch f.Status {
	case "":
	case StatusOpen, StatusPosting, StatusPosted, StatusDiscarded, StatusWithdrawn:
		q = q.WhereEq("status", f.Status)
	default:
		return nil, fmt.Errorf("validation: status %q must be open, posting, posted, discarded or withdrawn", f.Status)
	}
	if f.PR != nil {
		q = q.WhereEq("pr", f.PR.Key())
	}
	rows, err := q.OrderByDesc("created_at").OrderBy("thread_id").Get(ctx)
	if err != nil {
		return nil, err
	}
	return toProposals(rows), nil
}

// CountOpen returns how many proposals wait on the user.
func (s *Store) CountOpen(ctx context.Context) (int, error) {
	return s.proposals(ctx).WhereEq("status", StatusOpen).Count(ctx)
}

// Events returns the first eventPage log entries after seq, across proposals, oldest first. The log keeps what
// became of each proposal rather than every step: a revision replaces the entry of the draft before it, and a
// failed post that of the failure before it.
func (s *Store) Events(ctx context.Context, after int64) ([]imodel.ProposalEvent, error) {
	rows, err := s.events(ctx).WhereGt("id", after).OrderBy("id").Limit(eventPage).Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]imodel.ProposalEvent, len(rows))
	for i, r := range rows {
		out[i] = toEvent(r)
	}
	return out, nil
}

// Wait returns the log entries after seq after that match (all when match is nil), a page of them at most, waiting
// up to timeout for one to arrive, and the last seq it read. See agentstore.WaitLog.
func (s *Store) Wait(ctx context.Context, after int64, timeout time.Duration, match func(imodel.ProposalEvent) bool) ([]imodel.ProposalEvent, int64, error) {
	return agentstore.WaitLog(ctx, agentstore.Log[imodel.ProposalEvent]{
		Watch: func() <-chan struct{} { return s.watchers.Watch("") },
		Read: func(ctx context.Context, after int64) ([]imodel.ProposalEvent, error) {
			return s.pageWith(ctx, after, match)
		},
		Seq: func(e imodel.ProposalEvent) int64 { return e.Seq },
	}, after, timeout, match)
}

// pageWith returns the first page of the log after seq after with an entry that matches, else its last page: Wait
// must not wait for a new entry while pages it hasn't read hold one.
func (s *Store) pageWith(ctx context.Context, after int64, match func(imodel.ProposalEvent) bool) ([]imodel.ProposalEvent, error) {
	for {
		page, err := s.Events(ctx, after)
		if err != nil || len(page) < eventPage || match == nil || slices.ContainsFunc(page, match) {
			return page, err
		}
		after = page[len(page)-1].Seq
	}
}

func (s *Store) changed(pr imodel.PRID) {
	s.watchers.Wake("")
	if s.OnChange != nil {
		s.OnChange(imodel.ProposalUpdate(pr))
	}
}

// appendEvent logs e, whose kind and outcome are set, on proposal r in place of the entries it supersedes, and
// returns its seq.
func (s *Store) appendEvent(ctx context.Context, r models.ReplyProposal, e models.ReplyProposalEvent, now time.Time) (int64, error) {
	e.UserID, e.Account, e.ProposalID, e.Source, e.CreatedAt = s.user, r.Account, r.ID, r.Source, now
	e.Owner, e.Repo, e.Number, e.ThreadID = r.Owner, r.Repo, r.Number, r.ThreadID
	if err := model.Create(ctx, &e); err != nil {
		return 0, err
	}
	superseded := []string{e.Kind}
	if e.Kind == KindRevised {
		superseded = append(superseded, KindProposed)
	}
	_, err := s.events(ctx).WhereEq("proposal_id", r.ID).WhereIn("kind", superseded).WhereLt("id", e.ID).Delete(ctx)
	return e.ID, err
}

// pruneFinished deletes the user's finished proposals beyond the newest maxFinished, and with them their events.
func (s *Store) pruneFinished(ctx context.Context) error {
	ids, err := s.proposals(ctx).WhereNotIn("status", liveStatuses).OrderByDesc("updated_at").OrderByDesc("id").Pluck[string](ctx, "id")
	if err != nil || len(ids) <= maxFinished {
		return err
	}
	_, err = s.proposals(ctx).WhereIn("id", ids[maxFinished:]).Delete(ctx)
	return err
}

// pruneAttempts deletes the user's attempts beyond the newest maxAttempts, but none for a proposal still to be posted.
func (s *Store) pruneAttempts(ctx context.Context) error {
	ids, err := s.allAttempts(ctx).OrderByDesc("id").Pluck[int64](ctx, "id")
	if err != nil || len(ids) <= maxAttempts {
		return err
	}
	live, err := s.proposals(ctx).WhereIn("status", liveStatuses).Pluck[string](ctx, "id")
	if err != nil {
		return err
	}
	_, err = s.allAttempts(ctx).WhereIn("id", ids[maxAttempts:]).WhereNotIn("proposal_id", live).Delete(ctx)
	return err
}

func prOf(r models.ReplyProposal) imodel.PRID {
	return imodel.PRID{Owner: r.Owner, Repo: r.Repo, Number: r.Number}
}

func toProposals(rows []models.ReplyProposal) []imodel.ReplyProposal {
	out := make([]imodel.ReplyProposal, len(rows))
	for i, r := range rows {
		out[i] = toProposal(r)
	}
	return out
}

func toProposal(r models.ReplyProposal) imodel.ReplyProposal {
	return imodel.ReplyProposal{
		ID: r.ID, Source: r.Source, Owner: r.Owner, Repo: r.Repo, Number: r.Number, ThreadID: r.ThreadID,
		Body: r.Body, Note: r.Note, Resolve: r.Resolve, Status: r.Status, URL: r.URL, Error: r.Error,
		CreatedAt: agentstore.FormatStamp(r.CreatedAt), UpdatedAt: agentstore.FormatStamp(r.UpdatedAt),
	}
}

func toEvent(r models.ReplyProposalEvent) imodel.ProposalEvent {
	return imodel.ProposalEvent{
		Seq: r.ID, ProposalID: r.ProposalID, Owner: r.Owner, Repo: r.Repo, Number: r.Number, ThreadID: r.ThreadID,
		Kind: r.Kind, Body: r.Body, Error: r.Error, URL: r.URL, CreatedAt: agentstore.FormatStamp(r.CreatedAt),
	}
}
