package review

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"app/internal/model"
)

const (
	// maxIdle is how many idle Sessions a workspace keeps for a quick return to their pull requests.
	maxIdle = 24
	// minIdle is how long a Session outlives its last use, so what it counts as posted (claimed) is there for a send
	// within the clock skew that lookups allow.
	minIdle = 2 * clockSkew
	// keepIdle is how long an idle Session keeps its pull request in memory.
	keepIdle = 30 * time.Minute
	// maxHolding is how many pull requests a workspace keeps an unsent review for.
	maxHolding = 50
)

// errTooManyDrafts refuses to open another pull request rather than drop an unsent review.
var errTooManyDrafts = fmt.Errorf("validation: you have unsent review comments on %d pull requests; submit or discard some first", maxHolding)

// repoName is a GitHub owner or repository name.
var repoName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// CheckID rejects an id that can't name a pull request; its parts go into GitHub's URLs.
func CheckID(id model.PRID) error {
	for _, name := range []string{id.Owner, id.Repo} {
		if !repoName.MatchString(name) || name == "." || name == ".." {
			return fmt.Errorf("validation: %q is not a pull request's owner/repo#number", id.String())
		}
	}
	if id.Number <= 0 {
		return errors.New("validation: the pull request number must be greater than zero")
	}
	return nil
}

// Sessions holds a workspace's review engines: one per pull request in use, and the local checkout's.
type Sessions struct {
	deps   Deps
	caches *caches
	local  *Session
	now    func() time.Time

	mu   sync.Mutex
	open map[string]*opened
	// sweeping is set while a sweep is due.
	sweeping bool
}

// opened is a pull request's Session and who uses it.
type opened struct {
	session *Session
	users   int
	usedAt  time.Time
}

// NewSessions returns the review engines of the workspace d describes, with nothing loaded.
func NewSessions(d Deps) *Sessions {
	c := &caches{}
	return &Sessions{deps: d, caches: c, local: newSession(d, model.PRID{}, c), now: time.Now, open: map[string]*opened{}}
}

// Local returns the local checkout's Session.
func (s *Sessions) Local() *Session { return s.local }

// With runs fn with the Session of pull request id, which stays open at least until fn returns.
//
// Error prefix: "validation:" — id names no pull request, or too many hold unsent reviews; else fn's error.
func (s *Sessions) With(id model.PRID, fn func(*Session) error) error {
	o, err := s.acquire(id)
	if err != nil {
		return err
	}
	defer s.release(o)
	return fn(o.session)
}

// Peek returns what pull request id's Session has loaded; ok is false when none is open or it has loaded nothing.
func (s *Sessions) Peek(id model.PRID) (l Loaded, ok bool) {
	s.mu.Lock()
	o := s.open[id.Key()]
	s.mu.Unlock()
	if o == nil {
		return Loaded{}, false
	}
	l = o.session.Loaded()
	return l, l.PR != nil
}

// Forget drops every Session, unsent reviews included: whoever signs in next must not see or send them.
func (s *Sessions) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.open {
		o.session.retired.Store(true)
	}
	clear(s.open)
}

// Holding reports whether anything would be lost by dropping every Session now: a call under way, or an unsent review.
func (s *Sessions) Holding() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.open {
		if o.users > 0 || o.session.holdsReview() {
			return true
		}
	}
	return false
}

func (s *Sessions) acquire(id model.PRID) (*opened, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.open[id.Key()]
	if o == nil {
		if err := s.makeRoom(); err != nil {
			return nil, err
		}
		o = &opened{session: newSession(s.deps, id, s.caches)}
		s.open[id.Key()] = o
	}
	o.users++
	o.usedAt = s.now()
	return o, nil
}

func (s *Sessions) release(o *opened) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o.users--
	o.usedAt = s.now()
	s.sweepLater()
}

// sweepLater has the idle Sessions dropped once they have been unused for keepIdle. Callers hold mu.
func (s *Sessions) sweepLater() {
	if s.sweeping {
		return
	}
	s.sweeping = true
	time.AfterFunc(keepIdle, s.sweep)
}

// sweep drops the Sessions unused for keepIdle, but none that holds an unsent review.
func (s *Sessions) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweeping = false
	idle, _ := s.idle()
	left := len(idle)
	for _, key := range idle {
		if s.now().Sub(s.open[key].usedAt) >= keepIdle {
			delete(s.open, key)
			left--
		}
	}
	if left > 0 {
		s.sweepLater()
	}
}

// idle lists the Sessions that can be dropped, longest unused first, and counts the unused ones that hold an unsent
// review. Callers hold mu.
func (s *Sessions) idle() (idle []string, holding int) {
	for key, o := range s.open {
		// A Session in use may hold prMu for as long as a submit takes, and isn't idle anyway.
		if o.users > 0 {
			continue
		}
		if o.session.holdsReview() {
			holding++
			continue
		}
		idle = append(idle, key)
	}
	slices.SortFunc(idle, func(a, b string) int {
		if c := s.open[a].usedAt.Compare(s.open[b].usedAt); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return idle, holding
}

// makeRoom drops the idle Sessions beyond maxIdle, longest unused first. One that holds an unsent review stays, and
// refuses a new Session once there are maxHolding of them. Callers hold mu.
func (s *Sessions) makeRoom() error {
	idle, holding := s.idle()
	if holding >= maxHolding {
		return errTooManyDrafts
	}
	for len(idle) >= maxIdle && s.now().Sub(s.open[idle[0]].usedAt) >= minIdle {
		delete(s.open, idle[0])
		idle = idle[1:]
	}
	return nil
}

// holdsReview reports whether dropping s would lose something the user or a later send needs: drafts, or a send or
// a pending review on GitHub still to settle.
func (s *Session) holdsReview() bool {
	s.prMu.Lock()
	defer s.prMu.Unlock()
	return len(s.pendingComments) > 0 || len(s.orphans) > 0 || len(s.uncertain) > 0 || len(s.immediate) > 0 ||
		s.parentAttempt != nil || s.pendingReviewID != 0
}
