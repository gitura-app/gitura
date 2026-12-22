package proposal

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

// recorder collects what a store's hooks report.
type recorder[T any] struct {
	mu   sync.Mutex
	list []T
}

func (r *recorder[T]) add(x T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, x)
}

func (r *recorder[T]) all() []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.list)
}

func TestStorePropose_NotFollowing_NoticesOncePerCall(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	var got recorder[model.Notice]
	s.OnNotice = got.add
	mustPropose(t, ctx, s, draft(1, "a"), draft(2, "b"))
	mustPropose(t, ctx, s, draft(1, "c"))
	_, _, err := s.Propose(ctx, "S", pr12, nil)
	require.Error(t, err)
	assert.Equal(t, []model.Notice{
		{Kind: model.NoticeProposal, Title: "2 replies to review on Acme/App#12", Body: "Claude", ID: "Acme/App#12"},
		{Kind: model.NoticeProposal, Title: "1 reply to review on Acme/App#12", Body: "Claude", ID: "Acme/App#12"},
	}, got.all())
}

func TestStoreFollow_BatchesFromAnyProcess_NoticedOnceEach(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	other := sibling(s)
	mustPropose(t, ctx, other, draft(9, "Before following"))
	var got recorder[model.Notice]
	s.OnNotice = got.add
	s.Follow(ctx, 10*time.Millisecond)

	mustPropose(t, ctx, other, draft(1, "a"), draft(2, "b"), draft(3, "c"))
	_, _, err := s.Propose(ctx, "Codex", model.PRID{Owner: "acme", Repo: "web", Number: 5}, []model.ReplyDraft{draft(1, "d")})
	require.NoError(t, err)

	assert.Eventually(t, func() bool { return len(got.all()) == 2 }, 2*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.ElementsMatch(t, []model.Notice{
		{Kind: model.NoticeProposal, Title: "3 replies to review on Acme/App#12", Body: "Claude", ID: "Acme/App#12"},
		{Kind: model.NoticeProposal, Title: "1 reply to review on acme/web#5", Body: "Codex", ID: "acme/web#5"},
	}, got.all())
}

func TestStoreFollow_ChangesFromAnotherProcess_ReportThePRAndWakeWaiters(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	other := sibling(s)
	p, seq, err := other.Propose(ctx, "S", pr12, []model.ReplyDraft{draft(1, "a")})
	require.NoError(t, err)
	var got recorder[model.ProposalUpdate]
	s.OnChange = got.add
	s.Follow(ctx, 10*time.Millisecond)
	want := model.ProposalUpdate{Owner: "Acme", Repo: "App", Number: 12}

	// Begin logs nothing, so only the row's updated_at tells.
	c, err := other.Begin(ctx, p[0].ID, "a", false)
	require.NoError(t, err)
	assert.Eventually(t, func() bool { return slices.Contains(got.all(), want) }, 2*time.Second, 10*time.Millisecond)

	done := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		done <- other.Complete(ctx, p[0].ID, c.Token, "u")
	}()
	events, _, err := s.Wait(ctx, seq, 10*time.Second, nil)
	require.NoError(t, err)
	require.NoError(t, <-done)
	require.Len(t, events, 1)
	assert.Equal(t, KindPosted, events[0].Kind)
	assert.NotContains(t, got.all(), model.ProposalUpdate{})

	mustPropose(t, ctx, other, draft(2, "b"))
	assert.Eventually(t, func() bool { return slices.Contains(got.all(), model.ProposalUpdate{}) }, 2*time.Second, 10*time.Millisecond)
}

func TestStoreFollow_SignInKnownLater_NoticesOnlyWhatIsNew(t *testing.T) {
	ctx, s, _ := newTestStore(t)
	other := sibling(s)
	other.Account = func() string { return "ann" }
	mustPropose(t, ctx, other, draft(9, "Before following"))
	var account atomic.Value
	account.Store("")
	s.Account = func() string { return account.Load().(string) }
	var got recorder[model.Notice]
	s.OnNotice = got.add
	s.Follow(ctx, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	account.Store("ann")
	time.Sleep(50 * time.Millisecond)

	mustPropose(t, ctx, other, draft(1, "a"))

	assert.Eventually(t, func() bool { return len(got.all()) > 0 }, 2*time.Second, 10*time.Millisecond)
	assert.Equal(t, []model.Notice{{Kind: model.NoticeProposal, Title: "1 reply to review on Acme/App#12", Body: "Claude", ID: "Acme/App#12"}}, got.all())
}
