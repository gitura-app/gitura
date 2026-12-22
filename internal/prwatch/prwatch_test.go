package prwatch

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"

	"app/internal/model"
)

func status(number, unresolved int) *model.PRStatus {
	return &model.PRStatus{PRID: model.PRID{Owner: "O", Repo: "r", Number: number}, State: "open", Mergeable: "mergeable", UnresolvedCount: unresolved}
}

// fakeGitHub answers with now's statuses, or err, and counts the polls.
type fakeGitHub struct {
	mu    sync.Mutex
	now   map[int]*model.PRStatus
	err   error
	polls int
}

func (f *fakeGitHub) set(s *model.PRStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now[s.Number] = s
}

func (f *fakeGitHub) polled() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.polls
}

func (f *fakeGitHub) fetch(_ context.Context, ids []model.PRID) ([]*model.PRStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.polls++
	out := make([]*model.PRStatus, len(ids))
	for i, id := range ids {
		if s := f.now[id.Number]; s != nil {
			c := *s
			out[i] = &c
		}
	}
	return out, f.err
}

// watching returns a watcher polling f every minute, and what tells the unresolved counts it reported.
func watching(ctx context.Context, f *fakeGitHub) (*Watcher, func() []int) {
	var mu sync.Mutex
	var reported []int
	w := &Watcher{Ctx: ctx, Every: time.Minute, Fetch: f.fetch, Changed: func(s model.PRStatus) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, s.UnresolvedCount)
	}}
	return w, func() []int {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(reported)
	}
}

// inBubble runs fn on synctest's clock, with a context that ends before the bubble does.
func inBubble(t *testing.T, fn func(ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		fn(ctx)
		cancel()
		synctest.Wait()
	})
}

func pass(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func TestWatcher_StatusChanges_ReportsEachChangeOnce(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}}
		w, reported := watching(ctx, f)
		w.Watch(status(1, 0), nil)

		pass(2*time.Minute + time.Second)
		assert.Empty(t, reported())
		f.set(status(1, 3))
		pass(2 * time.Minute)
		assert.Equal(t, []int{3}, reported())
	})
}

func TestWatcher_LeaseEnds_StopsPollingUntilAskedAgain(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}}
		w, _ := watching(ctx, f)
		w.Watch(status(1, 0))
		pass(Lease + 2*time.Minute)
		done := f.polled()
		pass(time.Hour)
		assert.Equal(t, done, f.polled())

		w.Watch(status(1, 0))
		pass(time.Minute + time.Second)
		assert.Equal(t, done+1, f.polled())
	})
}

func TestWatcher_NobodyListening_DoesNotAskGitHub(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 2)}}
		w, reported := watching(ctx, f)
		var listening atomic.Bool
		w.Listening = listening.Load
		w.Watch(status(1, 0))
		pass(3 * time.Minute)
		assert.Zero(t, f.polled())

		listening.Store(true)
		pass(time.Minute)
		assert.Equal(t, []int{2}, reported())
	})
}

func TestWatcherPoke_WatchedPR_ChecksSoonAndIgnoresOthers(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 1)}}
		w, reported := watching(ctx, f)
		w.Poke(model.PRID{Owner: "o", Repo: "r", Number: 1})
		w.Watch(status(1, 0))
		w.Poke(model.PRID{Owner: "o", Repo: "r", Number: 2})
		pass(5 * time.Second)
		assert.Zero(t, f.polled())

		w.Poke(model.PRID{Owner: "o", Repo: "R", Number: 1})
		pass(pokeDelay + time.Second)
		assert.Equal(t, []int{1}, reported())
	})
}

func TestWatcher_MergeabilityBeingWorkedOut_IsNoChange(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		conflicting := status(1, 0)
		conflicting.HasConflicts, conflicting.Mergeable = true, "conflicting"
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}}
		f.now[1].Mergeable = "unknown"
		w, reported := watching(ctx, f)
		w.Watch(conflicting)
		pass(time.Minute + time.Second)
		f.set(conflicting)
		pass(time.Minute)
		assert.Empty(t, reported())

		f.set(status(1, 0))
		pass(time.Minute)
		assert.Len(t, reported(), 1)
	})
}

func TestWatcher_PollFailsPartly_ReportsWhatWasReadAndBacksOff(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 4)}, err: errors.New("github: 502")}
		w, reported := watching(ctx, f)
		w.Watch(status(1, 0), status(2, 0))
		pass(time.Minute + time.Second)
		assert.Equal(t, []int{4}, reported())
		assert.Equal(t, 1, f.polled())
		pass(time.Minute)
		assert.Equal(t, 1, f.polled(), "the second poll waits twice as long")
		pass(time.Minute)
		assert.Equal(t, 2, f.polled())
	})
}

func TestWatcherForget_PRsWatched_StopsWatching(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 1)}}
		w, _ := watching(ctx, f)
		w.Watch(status(1, 0))
		w.Forget()
		pass(5 * time.Minute)
		assert.Zero(t, f.polled())
	})
}

func TestWatcherWatch_TooMany_DropsTheOnesAskedForLongestAgo(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		w, _ := watching(ctx, &fakeGitHub{})
		w.Watch(status(1, 0))
		pass(time.Second)
		for n := 2; n <= maxWatched+1; n++ {
			w.Watch(status(n, 0))
		}
		assert.Len(t, w.watched, maxWatched)
		assert.NotContains(t, w.watched, status(1, 0).Key())
	})
}

func TestBackoff_RateLimit_WaitsForTheReset(t *testing.T) {
	limited := &github.RateLimitError{Rate: github.Rate{Reset: github.Timestamp{Time: time.Now().Add(time.Hour)}}, Response: &http.Response{}}

	assert.Greater(t, backoff(time.Minute, 0, errors.Join(limited)), 59*time.Minute)
	assert.Equal(t, 2*time.Minute, backoff(time.Minute, 0, errors.New("x")))
	assert.Equal(t, maxBackoff, backoff(time.Minute, 30, errors.New("x")))
}

func TestWatch_AskedAgainAfterAChange_ReportsIt(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}}
		w, reported := watching(ctx, f)
		w.Watch(status(1, 0))
		pass(90 * time.Second)
		f.set(status(1, 3))
		w.Watch(status(1, 3))
		pass(8 * time.Minute)
		assert.Equal(t, []int{3}, reported(), "the first tab must hear of it")
	})
}

func TestWatcherPoke_BackingOff_WaitsForTheBackoff(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}, err: &github.RateLimitError{Rate: github.Rate{Reset: github.Timestamp{Time: time.Now().Add(8 * time.Minute)}}}}
		w, _ := watching(ctx, f)
		w.Watch(status(1, 0))
		pass(90 * time.Second)
		assert.Equal(t, 1, f.polled())
		w.Poke(status(1, 0).PRID)
		pass(5 * time.Minute)
		assert.Equal(t, 1, f.polled(), "GitHub said when to come back")
	})
}

func TestWatch_DuringASlowPoll_KeepsTheLaterStatus(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}}
		w, reported := watching(ctx, f)
		w.Fetch = func(ctx context.Context, ids []model.PRID) ([]*model.PRStatus, error) {
			out, err := f.fetch(ctx, ids)
			time.Sleep(10 * time.Second)
			return out, err
		}
		w.Watch(status(1, 0))
		pass(65 * time.Second)
		f.set(status(1, 5))
		w.Watch(status(1, 5))
		pass(3 * time.Minute)
		assert.Equal(t, []int{5}, reported(), "the poll read the older status before it")
	})
}

func TestWatch_ToldMergeabilityIsUnknown_HearsWhenItSettles(t *testing.T) {
	inBubble(t, func(ctx context.Context) {
		f := &fakeGitHub{now: map[int]*model.PRStatus{1: status(1, 0)}}
		w, reported := watching(ctx, f)
		unsure := status(1, 0)
		unsure.Mergeable = unknown
		w.Watch(unsure)
		pass(4 * time.Minute)
		assert.Equal(t, []int{0}, reported())
	})
}
