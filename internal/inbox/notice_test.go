package inbox

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

// notices records what a store reports through OnNotice.
type notices struct {
	mu   sync.Mutex
	list []model.Notice
}

func (n *notices) add(x model.Notice) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.list = append(n.list, x)
}

func (n *notices) titles() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]string, len(n.list))
	for i, x := range n.list {
		out[i] = x.Title
	}
	return out
}

func TestStorePost_NotFollowing_NoticesNewItemsOnly(t *testing.T) {
	s := newTestStore(t)
	var got notices
	s.OnNotice = got.add
	it := mustPost(t, s, post("k1", "Reply to #1"))
	mustPost(t, s, post("k1", "Reply to #1, again"))

	require.Len(t, got.list, 1)
	assert.Equal(t, model.Notice{Kind: model.NoticeInbox, Title: "Reply to #1", Body: "Support sweep", ID: it.ID}, got.list[0])
}

func TestStoreFollow_PostsFromAnyProcess_NoticedOnceAfterStart(t *testing.T) {
	s := newTestStore(t)
	other := NewStore(s.user)
	other.now = s.now
	mustPost(t, other, post("old", "Before following"))
	var got notices
	s.OnNotice = got.add
	s.Follow(testCtx(t), 10*time.Millisecond)

	mustPost(t, other, post("k1", "From a script"))
	mustPost(t, s, post("k2", "From this window"))

	assert.Eventually(t, func() bool { return len(got.titles()) == 2 }, 2*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.ElementsMatch(t, []string{"From a script", "From this window"}, got.titles())
}

func TestStoreFollow_PostInStartupMillisecond_NotNoticed(t *testing.T) {
	s := newTestStore(t)
	frozen := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return frozen }
	other := NewStore(s.user)
	other.now = s.now
	mustPost(t, other, post("old", "Same millisecond as startup"))
	var got notices
	s.OnNotice = got.add
	s.Follow(testCtx(t), 10*time.Millisecond)

	mustPost(t, other, post("new", "After startup"))

	assert.Eventually(t, func() bool { return len(got.titles()) == 1 }, 2*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []string{"After startup"}, got.titles())
}
