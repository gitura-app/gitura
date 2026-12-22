package proposal

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestStoreBegin_OpenProposal_HoldsTheUsersTextUnlogged(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "Draft"))[0]
	c, err := s.Begin(ctx, p.ID, "Edited", false)
	require.NoError(t, err)
	assert.NotEmpty(t, c.Token)
	assert.Empty(t, c.Earlier)
	assert.Equal(t, []any{"Edited", false, StatusPosting}, []any{c.Proposal.Body, c.Proposal.Resolve, c.Proposal.Status})
	assert.Equal(t, c.Proposal, mustGet(t, ctx, s, p.ID))
	assert.Equal(t, []string{KindProposed}, kinds(t, ctx, s))
}

func TestStoreBegin_Concurrent_OnlyOneWins(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	s.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	const n = 8
	errs := make(chan error, n)
	for range n {
		go func() {
			_, err := sibling(s).Begin(ctx, p.ID, "x", false)
			errs <- err
		}()
	}
	won := 0
	for range n {
		if err := <-errs; err == nil {
			won++
		} else {
			assertPrefix(t, err, "conflict:")
		}
	}
	assert.Equal(t, 1, won)
}

func TestStoreBegin_BadBodyOrFinished_IsRefused(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	for _, body := range []string{" ", "\xff", strings.Repeat("x", maxBodyChars+1)} {
		_, err := s.Begin(ctx, p.ID, body, false)
		assertPrefix(t, err, "validation:")
	}
	_, err := s.Begin(ctx, "nope", "x", false)
	require.ErrorIs(t, err, ErrNotFound)
	require.NoError(t, s.Discard(ctx, p.ID))
	_, err = s.Begin(ctx, p.ID, "x", false)
	assertPrefix(t, err, "conflict:")
}

func TestStoreBegin_ClaimAtOrPastTTL_IsTakenOverOnlyPast(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	at := start
	s.now = func() time.Time { return at }
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	first, err := s.Begin(ctx, p.ID, "First", false)
	require.NoError(t, err)

	at = start.Add(ClaimTTL)
	_, err = s.Begin(ctx, p.ID, "Second", false)
	assertPrefix(t, err, "conflict:")

	at = start.Add(ClaimTTL + time.Millisecond)
	second, err := s.Begin(ctx, p.ID, "Second", false)
	require.NoError(t, err)
	require.Len(t, second.Earlier, 1)
	assert.Equal(t, "First", second.Earlier[0].Body)
	assert.Equal(t, start, second.Earlier[0].StartedAt)

	assertPrefix(t, s.Complete(ctx, p.ID, first.Token, "u"), "conflict:")
	assertPrefix(t, s.Fail(ctx, p.ID, first.Token, "m", true), "conflict:")
	require.NoError(t, s.Complete(ctx, p.ID, second.Token, "u"))
}

func TestStoreBegin_SecondCrash_ReportsEveryAttemptOnce(t *testing.T) {
	ctx, s, c := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	var last Claim
	for _, body := range []string{"First", "Second", "First", "Third"} {
		var err error
		last, err = s.Begin(ctx, p.ID, body, false)
		require.NoError(t, err)
		c.advance(ClaimTTL)
	}
	require.Len(t, last.Earlier, 2)
	assert.Equal(t, "First", last.Earlier[0].Body)
	assert.Equal(t, "Second", last.Earlier[1].Body)
	assert.True(t, last.Earlier[0].StartedAt.Before(last.Earlier[1].StartedAt))
}

func TestStoreComplete_HeldClaim_PostsAndLogsTheSentText(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "Draft"))[0]
	c, err := s.Begin(ctx, p.ID, "Edited", true)
	require.NoError(t, err)
	assertPrefix(t, s.Complete(ctx, p.ID, "", "u"), "conflict:")
	require.NoError(t, s.Complete(ctx, p.ID, c.Token, "https://github.com/r1"))

	got := mustGet(t, ctx, s, p.ID)
	assert.Equal(t, []string{StatusPosted, "https://github.com/r1", "Edited"}, []string{got.Status, got.URL, got.Body})
	events, err := s.Events(ctx, 0)
	require.NoError(t, err)
	e := events[len(events)-1]
	assert.Equal(t, []string{KindPosted, "Edited", "https://github.com/r1"}, []string{e.Kind, e.Body, e.URL})

	assertPrefix(t, s.Complete(ctx, p.ID, c.Token, "again"), "conflict:")
	assertPrefix(t, s.Fail(ctx, p.ID, "", "m", false), "conflict:")
}

func TestStoreFail_CertainOrNot_ReopensAndKeepsUncertainAttempts(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		ctx, s, _ := newTestStore(t)
		p := mustPropose(t, ctx, s, draft(7, "Draft"))[0]
		c, err := s.Begin(ctx, p.ID, "Edited", false)
		require.NoError(t, err)
		require.NoError(t, s.Fail(ctx, p.ID, c.Token, " Timed out ", uncertain))

		got := mustGet(t, ctx, s, p.ID)
		assert.Equal(t, []string{StatusOpen, "Timed out", "Edited"}, []string{got.Status, got.Error, got.Body})
		assert.Equal(t, []string{KindProposed, KindFailed}, kinds(t, ctx, s))
		assertPrefix(t, s.Complete(ctx, p.ID, c.Token, "u"), "conflict:")

		revised := mustPropose(t, ctx, s, draft(7, "Revised"))[0]
		again, err := s.Begin(ctx, p.ID, "Revised", false)
		require.NoError(t, err)
		assert.Empty(t, again.Proposal.Error)
		if uncertain {
			assert.Equal(t, "Timed out", revised.Error)
			require.Len(t, again.Earlier, 1)
			assert.Equal(t, "Edited", again.Earlier[0].Body)
		} else {
			assert.Empty(t, revised.Error)
			assert.Empty(t, again.Earlier)
		}
	}
}

func TestStoreFail_BlankOrLongMessage_KeepsAReadableOne(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	for message, want := range map[string]string{
		" ":       "The reply couldn’t be posted.",
		"\xffBad": "Bad",
		"x" + strings.Repeat("é", maxErrorBytes): "x" + strings.Repeat("é", (maxErrorBytes-1)/2) + "…",
	} {
		c, err := s.Begin(ctx, p.ID, "x", false)
		require.NoError(t, err)
		require.NoError(t, s.Fail(ctx, p.ID, c.Token, message, false))
		assert.Equal(t, want, mustGet(t, ctx, s, p.ID).Error)
	}
}

func TestStorePropose_ClaimOutlivedTTL_ReopensAndKeepsTheAttempt(t *testing.T) {
	ctx, s, c := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(7, "x"))[0]
	dead, err := s.Begin(ctx, p.ID, "Sent", false)
	require.NoError(t, err)
	c.advance(ClaimTTL)

	revised := mustPropose(t, ctx, s, draft(7, "Revised"))[0]
	assert.Equal(t, []string{p.ID, StatusOpen}, []string{revised.ID, revised.Status})
	assertPrefix(t, s.Complete(ctx, p.ID, dead.Token, "u"), "conflict:")
	next, err := s.Begin(ctx, p.ID, "Revised", false)
	require.NoError(t, err)
	require.Len(t, next.Earlier, 1)
	assert.Equal(t, "Sent", next.Earlier[0].Body)
}

func TestStoreDrop_OpenThenFinished_LogsOnce(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(1, "a"), draft(2, "b"))
	require.NoError(t, s.Discard(ctx, p[0].ID))
	require.NoError(t, s.Withdraw(ctx, p[0].ID))
	require.NoError(t, s.Withdraw(ctx, p[1].ID))
	require.NoError(t, s.Discard(ctx, p[1].ID))
	assert.Equal(t, StatusDiscarded, mustGet(t, ctx, s, p[0].ID).Status)
	assert.Equal(t, StatusWithdrawn, mustGet(t, ctx, s, p[1].ID).Status)
	assert.Equal(t, []string{KindProposed, KindProposed, KindDiscarded, KindWithdrawn}, kinds(t, ctx, s))
	require.ErrorIs(t, s.Discard(ctx, "nope"), ErrNotFound)
}

func TestStoreDrop_BeingPosted_IsRefusedUntilTheClaimExpires(t *testing.T) {
	ctx, s, c := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(1, "a"), draft(2, "b"))
	for _, x := range p {
		_, err := s.Begin(ctx, x.ID, "x", false)
		require.NoError(t, err)
	}
	assertPrefix(t, s.Discard(ctx, p[0].ID), "conflict:")
	assertPrefix(t, s.Withdraw(ctx, p[1].ID), "conflict:")
	c.advance(ClaimTTL)
	require.NoError(t, s.Discard(ctx, p[0].ID))
	require.NoError(t, s.Withdraw(ctx, p[1].ID))
}

func TestStoreOnChange_EveryWrite_ReportsThePR(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	var got []model.ProposalUpdate
	s.OnChange = func(u model.ProposalUpdate) { got = append(got, u) }
	p := mustPropose(t, ctx, s, draft(7, "x"), draft(8, "y"))
	c, err := s.Begin(ctx, p[0].ID, "x", false)
	require.NoError(t, err)
	require.NoError(t, s.Complete(ctx, p[0].ID, c.Token, "u"))
	require.NoError(t, s.Discard(ctx, p[1].ID))
	require.NoError(t, s.Discard(ctx, p[1].ID))
	want := model.ProposalUpdate{Owner: "Acme", Repo: "App", Number: 12}
	assert.Equal(t, []model.ProposalUpdate{want, want, want, want}, got)
}

func TestStore_RacingWritersOnOnePR_NeverFailOnTheDatabase(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	p := mustPropose(t, ctx, s, draft(1, "a"), draft(2, "b"), draft(3, "c"))
	writes := []func(*Store) error{
		func(s *Store) error {
			_, _, err := s.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(3, "x"), draft(4, "y"), draft(1, "z")})
			return err
		},
		func(s *Store) error {
			c, err := s.Begin(ctx, p[0].ID, "sent", false)
			if err != nil {
				return err
			}
			return s.Fail(ctx, p[0].ID, c.Token, "no", false)
		},
		func(s *Store) error { return s.Discard(ctx, p[1].ID) },
		func(s *Store) error { return s.Withdraw(ctx, p[2].ID) },
	}
	const rounds = 3
	errs := make(chan error, rounds*len(writes))
	for range rounds {
		for _, write := range writes {
			go func() { errs <- write(sibling(s)) }()
		}
	}
	for range cap(errs) {
		if err := <-errs; err != nil {
			assertPrefix(t, err, "conflict:")
		}
	}
}

func TestStoreBegin_ProposedAgainAfterAnUncertainPost_ReportsIt(t *testing.T) {
	for name, drop := range map[string]func(context.Context, *Store, string) error{
		"withdrawn": func(ctx context.Context, s *Store, id string) error { return s.Withdraw(ctx, id) },
		"discarded": func(ctx context.Context, s *Store, id string) error { return s.Discard(ctx, id) },
	} {
		t.Run(name, func(t *testing.T) {
			ctx, s, _ := newTestStore(t)
			p := mustPropose(t, ctx, s, draft(7, "x"), draft(8, "x"))
			c, err := s.Begin(ctx, p[0].ID, "Sent", false)
			require.NoError(t, err)
			require.NoError(t, s.Fail(ctx, p[0].ID, c.Token, "Timed out", true))
			require.NoError(t, drop(ctx, s, p[0].ID))

			next, _, err := s.Propose(ctx, "Codex", model.PRID{Owner: "acme", Repo: "app", Number: 12}, []model.ReplyDraft{draft(7, "y")})
			require.NoError(t, err)
			c, err = s.Begin(ctx, next[0].ID, "Again", false)
			require.NoError(t, err)
			require.Len(t, c.Earlier, 1)
			assert.Equal(t, "Sent", c.Earlier[0].Body)
			other, err := s.Begin(ctx, p[1].ID, "x", false)
			require.NoError(t, err)
			assert.Empty(t, other.Earlier, "another thread's attempts are its own")

			require.NoError(t, s.Complete(ctx, next[0].ID, c.Token, "u"))
			last := mustPropose(t, ctx, s, draft(7, "z"))[0]
			c, err = s.Begin(ctx, last.ID, "z", false)
			require.NoError(t, err)
			assert.Empty(t, c.Earlier, "a confirmed post settles them")
		})
	}
}

func TestStoreBegin_AttemptsPastTheCap_KeepsThoseStillToBePosted(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	uncertain := func(thread int64) string {
		p := mustPropose(t, ctx, s, draft(thread, "x"))[0]
		c, err := s.Begin(ctx, p.ID, "x", false)
		require.NoError(t, err)
		require.NoError(t, s.Fail(ctx, p.ID, c.Token, "Timed out", true))
		return p.ID
	}
	waiting := uncertain(7)
	for range maxAttempts + 2 {
		require.NoError(t, s.Withdraw(ctx, uncertain(8)))
	}

	kept, err := s.allAttempts(ctx).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, maxAttempts+1, kept)
	c, err := s.Begin(ctx, waiting, "x", false)
	require.NoError(t, err)
	assert.Len(t, c.Earlier, 1, "its next post must still look for the first")
}
