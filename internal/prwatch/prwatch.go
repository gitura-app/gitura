// Package prwatch tells a workspace when pull requests someone has on screen change on GitHub. GitHub sends webhooks
// only to those who administer a repository, so it asks for their status every so often instead.
package prwatch

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/logger"
	"app/internal/model"
)

const (
	// Lease is how long a pull request is watched after it was last asked for: ask again sooner to keep it.
	Lease = 10 * time.Minute
	// maxWatched is how many pull requests one workspace watches; the ones asked for longest ago leave first.
	maxWatched = 200
	// pokeDelay gives GitHub time to show a change just made through its API.
	pokeDelay = time.Second
	// maxBackoff caps the wait after failed polls.
	maxBackoff = 10 * time.Minute
	// unknown is the Mergeable of a pull request GitHub is still working out.
	unknown = "unknown"
)

// Watcher polls the pull requests of one workspace, while any is watched and someone listens.
type Watcher struct {
	// Ctx ends the watching.
	Ctx context.Context
	// Every is the time between polls; 0 never polls.
	Every time.Duration
	// Fetch returns the status of each of ids, nil for one the user can't see.
	Fetch func(ctx context.Context, ids []model.PRID) ([]*model.PRStatus, error)
	// Changed is told of each watched pull request whose status changed.
	Changed func(model.PRStatus)
	// Listening reports whether anyone would hear Changed; nil is always.
	Listening func() bool

	mu      sync.Mutex
	watched map[string]*watch
	running bool
	poked   chan struct{}
	// seq numbers the statuses clients brought and the polls, so a poll never replaces a status fetched after it began.
	seq int64
}

// watch is one pull request watched until expires, and its status as last seen.
type watch struct {
	seen    model.PRStatus
	expires time.Time
	// unsettled is set while a client was told GitHub is still working out whether it can merge.
	unsettled bool
	// at is the Watcher's seq when a client last brought the status.
	at int64
}

// Watch watches the pull requests of statuses, just fetched, for a Lease; nil ones are skipped. One that was watched
// already and changed since is reported, as whoever asked for it before hasn't heard.
func (w *Watcher) Watch(statuses ...*model.PRStatus) {
	if w.Every <= 0 {
		return
	}
	for _, s := range w.lease(statuses) {
		w.Changed(*s)
	}
}

// lease is Watch without the reports: it returns what to report.
func (w *Watcher) lease(statuses []*model.PRStatus) (changed []*model.PRStatus) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.watched == nil {
		w.watched, w.poked = map[string]*watch{}, make(chan struct{}, 1)
	}
	for _, s := range statuses {
		if s == nil {
			continue
		}
		one := w.watched[s.Key()]
		if one == nil {
			one = &watch{seen: *s}
			w.watched[s.Key()] = one
		} else if now := *s; one.moved(&now) {
			changed = append(changed, &now)
		}
		one.unsettled = one.unsettled || s.Mergeable == unknown
		w.seq++
		one.at, one.expires = w.seq, time.Now().Add(Lease)
	}
	for len(w.watched) > maxWatched {
		delete(w.watched, w.oldest())
	}
	if !w.running && len(w.watched) > 0 {
		w.running = true
		go w.run()
	}
	return changed
}

// oldest is the key of the watch that expires first. Callers hold mu.
func (w *Watcher) oldest() string {
	var key string
	for k, one := range w.watched {
		if key == "" || one.expires.Before(w.watched[key].expires) {
			key = k
		}
	}
	return key
}

// Poke polls soon rather than at the next turn when id is watched: this workspace just changed it.
func (w *Watcher) Poke(id model.PRID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.watched[id.Key()] == nil {
		return
	}
	select {
	case w.poked <- struct{}{}:
	default:
	}
}

// Forget stops watching every pull request, as when the user signs out.
func (w *Watcher) Forget() {
	w.mu.Lock()
	defer w.mu.Unlock()
	clear(w.watched)
}

// run polls until nothing is watched or Ctx ends.
func (w *Watcher) run() {
	wait, failures := w.Every, 0
	for {
		if !w.sleep(wait, failures == 0) {
			w.mu.Lock()
			w.running = false
			w.mu.Unlock()
			return
		}
		ids := w.live()
		if ids == nil {
			return
		}
		if w.Listening != nil && !w.Listening() {
			wait = w.Every
			continue
		}
		if err := w.poll(ids); err != nil {
			wait = backoff(w.Every, failures, err)
			failures++
			logger.L.Warn("prwatch: could not check the watched pull requests", "retry_in", wait, "err", err)
			continue
		}
		wait, failures = w.Every, 0
	}
}

// sleep waits for d, or for pokeDelay once poked when pokes count, which they don't during a backoff; false when Ctx
// ended.
func (w *Watcher) sleep(d time.Duration, pokes bool) bool {
	poked := w.poked
	if !pokes {
		poked = nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-w.Ctx.Done():
		return false
	case <-timer.C:
		return true
	case <-poked:
	}
	select {
	case <-w.Ctx.Done():
		return false
	case <-time.After(pokeDelay):
		return true
	}
}

// live drops the expired watches and returns what is left; nil, with running unset, when nothing is.
func (w *Watcher) live() []model.PRID {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	var ids []model.PRID
	for key, one := range w.watched {
		if now.After(one.expires) {
			delete(w.watched, key)
			continue
		}
		ids = append(ids, one.seen.PRID)
	}
	if len(ids) == 0 {
		w.running = false
	}
	return ids
}

// poll fetches ids and reports those that changed, also when only part of them could be read.
func (w *Watcher) poll(ids []model.PRID) error {
	w.mu.Lock()
	w.seq++
	began := w.seq
	w.mu.Unlock()
	statuses, err := w.Fetch(w.Ctx, ids)
	for _, s := range statuses {
		if s != nil && w.moved(s, began) {
			w.Changed(*s)
		}
	}
	return err
}

// moved records s, fetched by the poll that began at seq began, and reports whether it differs from what was seen
// before. It ignores one a client has brought a later status for.
func (w *Watcher) moved(s *model.PRStatus, began int64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	one := w.watched[s.Key()]
	return one != nil && one.at < began && one.moved(s)
}

// moved records s and reports whether it differs from what was seen before. Callers hold the Watcher's mu.
func (one *watch) moved(s *model.PRStatus) bool {
	settled := one.unsettled && s.Mergeable != unknown
	one.unsettled = one.unsettled && !settled
	if s.Mergeable == unknown {
		// GitHub is still working it out, as after every push to the base branch.
		s.HasConflicts, s.Mergeable = one.seen.HasConflicts, one.seen.Mergeable
	}
	before := one.seen.Version()
	one.seen = *s
	return settled || s.Version() != before
}

// backoff is how long to wait after a poll that failed with err, the last of failures+1: twice as long each time,
// and at least until a rate limit err reports has reset.
func backoff(every time.Duration, failures int, err error) time.Duration {
	wait := min(every<<min(failures+1, 8), maxBackoff)
	var rl *github.RateLimitError
	var abuse *github.AbuseRateLimitError
	switch {
	case errors.As(err, &rl):
		return max(wait, time.Until(rl.Rate.Reset.Time))
	case errors.As(err, &abuse):
		return max(wait, abuse.GetRetryAfter())
	}
	return wait
}
