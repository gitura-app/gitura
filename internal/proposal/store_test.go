package proposal

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	lmodel "go.laravel.com/model"

	"app/internal/agentstore"
	"app/internal/model"
	"app/internal/testdb"
	"app/models"
)

var pr12 = model.PRID{Owner: "Acme", Repo: "App", Number: 12}

// clock is a store's time, moving one second per reading so timestamps differ and sort.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.advance(time.Second)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func newTestStore(t *testing.T) (context.Context, *Store, *clock) {
	t.Helper()
	ctx, user := testdb.Context(t)
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	s := NewStore(user)
	s.now = c.now
	return ctx, s, c
}

// sibling is another process's store over the same user's rows.
func sibling(s *Store) *Store {
	o := NewStore(s.user)
	o.now = s.now
	return o
}

func draft(thread int64, body string) model.ReplyDraft {
	return model.ReplyDraft{ThreadID: thread, Body: body, Note: "Fixed in abc123", Resolve: true}
}

func mustPropose(t *testing.T, ctx context.Context, s *Store, drafts ...model.ReplyDraft) []model.ReplyProposal {
	t.Helper()
	out, _, err := s.Propose(ctx, "Claude", pr12, drafts)
	require.NoError(t, err)
	return out
}

func mustGet(t *testing.T, ctx context.Context, s *Store, id string) model.ReplyProposal {
	t.Helper()
	p, err := s.Get(ctx, id)
	require.NoError(t, err)
	return p
}

func kinds(t *testing.T, ctx context.Context, s *Store) []string {
	t.Helper()
	events, err := s.Events(ctx, 0)
	require.NoError(t, err)
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.Kind
	}
	return out
}

func assertPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), prefix), err.Error())
}

func TestStorePropose_NewThreads_AreOpenInDraftOrder(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	out, seq, err := s.Propose(ctx, " Claude ", pr12, []model.ReplyDraft{draft(7, "Done."), {ThreadID: 3, Body: "No."}})
	require.NoError(t, err)
	require.Len(t, out, 2)
	assert.Equal(t, model.ReplyProposal{
		ID: out[0].ID, Source: "Claude", Owner: "Acme", Repo: "App", Number: 12, ThreadID: 7, Body: "Done.",
		Note: "Fixed in abc123", Resolve: true, Status: StatusOpen, CreatedAt: out[0].CreatedAt, UpdatedAt: out[0].CreatedAt,
	}, out[0])
	assert.Equal(t, int64(3), out[1].ThreadID)
	assert.Equal(t, out[0], mustGet(t, ctx, s, out[0].ID))

	events, err := s.Events(ctx, 0)
	require.NoError(t, err)
	require.Len(t, events, 2)
	assert.Equal(t, seq, events[1].Seq)
	assert.Equal(t, model.ProposalEvent{
		Seq: events[0].Seq, ProposalID: out[0].ID, Owner: "Acme", Repo: "App", Number: 12, ThreadID: 7,
		Kind: KindProposed, CreatedAt: out[0].CreatedAt,
	}, events[0])
}

func TestStorePropose_OpenThreadAnyCase_RevisesInPlace(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	first := mustPropose(t, ctx, s, draft(7, "Old"))[0]
	out, _, err := s.Propose(ctx, "Codex", model.PRID{Owner: "acme", Repo: "APP", Number: 12}, []model.ReplyDraft{{ThreadID: 7, Body: "New"}, draft(8, "Other")})
	require.NoError(t, err)
	assert.Equal(t, first.ID, out[0].ID)
	assert.NotEqual(t, first.ID, out[1].ID)

	got := mustGet(t, ctx, s, first.ID)
	assert.Equal(t, out[0], got)
	assert.Equal(t, []any{"New", "", false, "Codex", "Acme"}, []any{got.Body, got.Note, got.Resolve, got.Source, got.Owner})
	assert.Greater(t, got.CreatedAt, first.CreatedAt)
	assert.Equal(t, []string{KindRevised, KindProposed}, kinds(t, ctx, s))
}

func TestStorePropose_OneThreadBeingPosted_RecordsNothing(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "Mine"))[0]
	_, err := s.Begin(ctx, p.ID, "Mine", false)
	require.NoError(t, err)

	_, _, err = s.Propose(ctx, "Claude", pr12, []model.ReplyDraft{draft(6, "New"), draft(7, "Again")})
	assertPrefix(t, err, "conflict:")
	list, err := s.List(ctx, Filter{})
	require.NoError(t, err)
	assert.Len(t, list, 1)
	assert.Equal(t, []string{KindProposed}, kinds(t, ctx, s))
}

func TestStorePropose_ThreadAlreadyPosted_AddsNewProposal(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "One"))[0]
	c, err := s.Begin(ctx, p.ID, "One", false)
	require.NoError(t, err)
	require.NoError(t, s.Complete(ctx, p.ID, c.Token, "https://github.com/x"))

	again := mustPropose(t, ctx, s, draft(7, "Two"))[0]
	assert.NotEqual(t, p.ID, again.ID)
	assert.Equal(t, StatusPosted, mustGet(t, ctx, s, p.ID).Status)
	assert.Equal(t, []string{KindProposed, KindPosted, KindProposed}, kinds(t, ctx, s))
}

func TestStorePropose_InvalidInput_ReturnsValidationError(t *testing.T) {
	many := make([]model.ReplyDraft, maxDrafts+1)
	for i := range many {
		many[i] = draft(int64(i+1), "x")
	}
	ctx, s, _ := newTestStore(t)
	for name, tc := range map[string]struct {
		source string
		pr     model.PRID
		drafts []model.ReplyDraft
	}{
		"no source":        {" ", pr12, []model.ReplyDraft{draft(1, "x")}},
		"source too long":  {strings.Repeat("x", maxSource+1), pr12, []model.ReplyDraft{draft(1, "x")}},
		"no owner":         {"S", model.PRID{Repo: "app", Number: 1}, []model.ReplyDraft{draft(1, "x")}},
		"slash in repo":    {"S", model.PRID{Owner: "acme", Repo: "app/x", Number: 1}, []model.ReplyDraft{draft(1, "x")}},
		"no number":        {"S", model.PRID{Owner: "acme", Repo: "app"}, []model.ReplyDraft{draft(1, "x")}},
		"number too large": {"S", model.PRID{Owner: "acme", Repo: "app", Number: 1 << 31}, []model.ReplyDraft{draft(1, "x")}},
		"name too long":    {"S", model.PRID{Owner: "acme", Repo: strings.Repeat("a", maxPR), Number: 1}, []model.ReplyDraft{draft(1, "x")}},
		"no drafts":        {"S", pr12, nil},
		"too many drafts":  {"S", pr12, many},
		"no thread":        {"S", pr12, []model.ReplyDraft{draft(0, "x")}},
		"same thread":      {"S", pr12, []model.ReplyDraft{draft(1, "x"), draft(1, "y")}},
		"blank body":       {"S", pr12, []model.ReplyDraft{draft(1, "x"), draft(2, " \n")}},
		"body not utf-8":   {"S", pr12, []model.ReplyDraft{draft(1, "ok \xff")}},
		"body too long":    {"S", pr12, []model.ReplyDraft{draft(1, strings.Repeat("x", maxBodyChars+1))}},
		"note too long":    {"S", pr12, []model.ReplyDraft{{ThreadID: 1, Body: "x", Note: strings.Repeat("x", maxNote+1)}}},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := s.Propose(ctx, tc.source, tc.pr, tc.drafts)
			assertPrefix(t, err, "validation:")
		})
	}
	assert.Empty(t, kinds(t, ctx, s))
}

func TestStorePropose_LongestInput_IsKeptWhole(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	body, source, note := strings.Repeat("😀", maxBodyChars), strings.Repeat("s", maxSource), strings.Repeat("n", maxNote)
	out, _, err := s.Propose(ctx, source, pr12, []model.ReplyDraft{{ThreadID: 1 << 40, Body: body, Note: note}})
	require.NoError(t, err)
	got := mustGet(t, ctx, s, out[0].ID)
	assert.True(t, got.Body == body && got.Source == source && got.Note == note && got.ThreadID == 1<<40)
	c, err := s.Begin(ctx, got.ID, body, false)
	require.NoError(t, err)
	require.NoError(t, s.Complete(ctx, got.ID, c.Token, "u"))
	events, err := s.Events(ctx, 0)
	require.NoError(t, err)
	assert.True(t, events[1].Body == body)
}

func TestStorePropose_Limits_CapUnfinishedAndBodySize(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	s.Limits = agentstore.Limits{Open: 2, Bytes: 10}
	_, _, err := s.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(1, "12345678901")})
	assertPrefix(t, err, "validation:")

	first := mustPropose(t, ctx, s, draft(1, "x"))[0]
	_, _, err = s.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(1, "y"), draft(2, "y"), draft(3, "y")})
	require.EqualError(t, err, "validation: you have 1 reply proposals that aren't finished and can keep 2, so 2 more don't fit. Post or discard some first.")
	assert.Equal(t, "x", mustGet(t, ctx, s, first.ID).Body)

	mustPropose(t, ctx, s, draft(1, "y"), draft(2, "y"))
	mustPropose(t, ctx, s, draft(1, "z"), draft(2, "z"))
	_, _, err = s.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(3, "y")})
	assertPrefix(t, err, "validation: you have 2 reply proposals")
	_, err = s.Begin(ctx, first.ID, "12345678901", false)
	assertPrefix(t, err, "validation:")

	require.NoError(t, s.Discard(ctx, first.ID))
	mustPropose(t, ctx, s, draft(3, "y"))
}

func TestStorePropose_ConcurrentSameThreads_KeepsOneEach(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	const n = 6
	errs := make(chan error, n)
	for i := range n {
		go func() {
			drafts := []model.ReplyDraft{draft(1, "a"), draft(2, "b")}
			if i%2 == 0 {
				drafts[0], drafts[1] = drafts[1], drafts[0]
			}
			_, _, err := sibling(s).Propose(ctx, "S", pr12, drafts)
			errs <- err
		}()
	}
	for range n {
		require.NoError(t, <-errs)
	}
	list, err := s.List(ctx, Filter{})
	require.NoError(t, err)
	assert.Len(t, list, 2)
	assert.Equal(t, []string{KindRevised, KindRevised}, kinds(t, ctx, s))
}

func TestReplyProposals_SecondLiveRowOnThread_IsRefusedByIndex(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	mustPropose(t, ctx, s, draft(7, "x"))
	row, err := s.proposals(ctx).First(ctx)
	require.NoError(t, err)
	for _, status := range []string{StatusOpen, StatusPosting, StatusPosted, StatusPosted} {
		row.ID, row.Status = "", status
		err := lmodel.Create(ctx, &row)
		if status == StatusPosted {
			assert.NoError(t, err)
		} else {
			assert.Error(t, err)
		}
	}
}

func TestStoreList_Filters_ReturnsNewestFirst(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	a := mustPropose(t, ctx, s, draft(1, "a"), draft(2, "b"))
	out, _, err := s.Propose(ctx, "S", model.PRID{Owner: "acme", Repo: "app", Number: 13}, []model.ReplyDraft{draft(1, "c")})
	require.NoError(t, err)
	require.NoError(t, s.Discard(ctx, a[0].ID))

	ids := func(f Filter) []string {
		list, err := s.List(ctx, f)
		require.NoError(t, err)
		require.NotNil(t, list)
		got := []string{}
		for _, p := range list {
			got = append(got, p.ID)
		}
		return got
	}
	assert.Equal(t, []string{out[0].ID, a[0].ID, a[1].ID}, ids(Filter{}))
	assert.Equal(t, []string{a[0].ID, a[1].ID}, ids(Filter{PR: &model.PRID{Owner: "ACME", Repo: "app", Number: 12}}))
	assert.Equal(t, []string{a[1].ID}, ids(Filter{PR: &pr12, Status: StatusOpen}))
	assert.Empty(t, ids(Filter{Status: StatusPosted}))
	_, err = s.List(ctx, Filter{Status: "done"})
	assertPrefix(t, err, "validation:")

	n, err := s.CountOpen(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
}

func TestStore_OtherUsersRows_AreOutOfReach(t *testing.T) {
	ctx, alice, _ := newTestStore(t)
	p := mustPropose(t, ctx, alice, draft(7, "Alice's"))[0]
	c, err := alice.Begin(ctx, p.ID, "Alice's", false)
	require.NoError(t, err)

	other := models.User{}
	require.NoError(t, lmodel.Create(ctx, &other))
	bob := NewStore(other.ID)
	bob.now = alice.now

	_, err = bob.Get(ctx, p.ID)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = bob.Begin(ctx, p.ID, "Bob's", false)
	require.ErrorIs(t, err, ErrNotFound)
	require.ErrorIs(t, bob.Complete(ctx, p.ID, c.Token, "u"), ErrNotFound)
	require.ErrorIs(t, bob.Fail(ctx, p.ID, c.Token, "m", false), ErrNotFound)
	require.ErrorIs(t, bob.Discard(ctx, p.ID), ErrNotFound)
	require.ErrorIs(t, bob.Withdraw(ctx, p.ID), ErrNotFound)
	list, err := bob.List(ctx, Filter{PR: &pr12})
	require.NoError(t, err)
	assert.Empty(t, list)
	n, err := bob.CountOpen(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)
	events, _, err := bob.Wait(ctx, 0, 10*time.Millisecond, nil)
	require.NoError(t, err)
	assert.Empty(t, events)

	bobs := mustPropose(t, ctx, bob, draft(7, "Bob's"))[0]
	assert.NotEqual(t, p.ID, bobs.ID)
	bobsClaim, err := bob.Begin(ctx, bobs.ID, "Bob's", false)
	require.NoError(t, err)
	assert.Empty(t, bobsClaim.Earlier)
	require.NoError(t, bob.Complete(ctx, bobs.ID, bobsClaim.Token, "u"))
	kept, err := alice.allAttempts(ctx).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, kept)
	assert.Equal(t, "Alice's", mustGet(t, ctx, alice, p.ID).Body)
	assert.Equal(t, StatusPosting, mustGet(t, ctx, alice, p.ID).Status)
}

func TestStoreWait_ProposeFromAnotherGoroutine_Wakes(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	done := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _, err := s.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(7, "x")})
		done <- err
	}()
	start := time.Now()
	events, last, err := s.Wait(ctx, 0, 10*time.Second, nil)
	require.NoError(t, err)
	require.NoError(t, <-done)
	require.Len(t, events, 1)
	assert.Equal(t, events[0].Seq, last)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestStoreWait_NoMatch_TimesOutPastWhatItRead(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	_, seq, err := s.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(7, "x")})
	require.NoError(t, err)
	events, last, err := s.Wait(ctx, 0, 20*time.Millisecond, func(e model.ProposalEvent) bool { return e.Kind == KindPosted })
	require.NoError(t, err)
	assert.NotNil(t, events)
	assert.Empty(t, events)
	assert.Equal(t, seq, last)
}

func TestStorePropose_RevisedOverAndOver_LogsOnlyTheLatestWithoutBodies(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	var seq int64
	for range 20 {
		var err error
		_, seq, err = s.Propose(ctx, "Claude", pr12, []model.ReplyDraft{draft(7, "x")})
		require.NoError(t, err)
	}
	events, err := s.Events(ctx, 0)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, seq, events[0].Seq)
	assert.Equal(t, KindRevised, events[0].Kind)
	assert.Empty(t, events[0].Body)
}

// proposeMany proposes on n threads from the first one on.
func proposeMany(t *testing.T, ctx context.Context, s *Store, first, n int) []model.ReplyProposal {
	t.Helper()
	var out []model.ReplyProposal
	for len(out) < n {
		batch := make([]model.ReplyDraft, min(maxDrafts, n-len(out)))
		for i := range batch {
			batch[i] = draft(int64(first+len(out)+i), "x")
		}
		out = append(out, mustPropose(t, ctx, s, batch...)...)
	}
	return out
}

func TestStoreDiscard_PastTheFinishedCap_DropsTheOldestWithItsEvents(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := proposeMany(t, ctx, s, 1, maxFinished+3)
	for _, x := range p[:maxFinished+1] {
		require.NoError(t, s.Discard(ctx, x.ID))
	}

	_, err := s.Get(ctx, p[0].ID)
	require.ErrorIs(t, err, ErrNotFound)
	assert.Equal(t, StatusDiscarded, mustGet(t, ctx, s, p[1].ID).Status)
	open, err := s.CountOpen(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, open, "open proposals are never dropped")
	logged, err := s.events(ctx).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2*maxFinished+2, logged)
}

func TestStoreEvents_LongLog_ComesInPages(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	proposeMany(t, ctx, s, 1, eventPage+2)
	first, err := s.Events(ctx, 0)
	require.NoError(t, err)
	require.Len(t, first, eventPage)
	rest, last, err := s.Wait(ctx, first[eventPage-1].Seq, time.Second, nil)
	require.NoError(t, err)
	require.Len(t, rest, 2)
	assert.Equal(t, rest[1].Seq, last)
}

func TestStoreWait_MatchPastTheFirstPages_IsReturnedAtOnce(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := proposeMany(t, ctx, s, 1, 2*eventPage+1)
	start := time.Now()
	events, last, err := s.Wait(ctx, 0, 10*time.Second, func(e model.ProposalEvent) bool { return e.ProposalID == p[2*eventPage].ID })
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, events[0].Seq, last)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestStoreBegin_AccountChangesMidway_StaysWithTheOneThatBegan(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	account := "ann"
	reads := 0
	s.Account = func() string {
		reads++
		return account
	}
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	reads = 0
	c, err := s.Begin(ctx, p.ID, "x", false)
	require.NoError(t, err)
	assert.Equal(t, 1, reads, "one write works on one account")

	account = ""
	_, err = s.Begin(ctx, p.ID, "x", false)
	require.ErrorContains(t, err, "auth:")
	require.NoError(t, s.Fail(ctx, p.ID, c.Token, "Timed out", true))

	account = "ann"
	c, err = s.Begin(ctx, p.ID, "x", false)
	require.NoError(t, err)
	assert.Len(t, c.Earlier, 1)
}
