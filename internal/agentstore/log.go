package agentstore

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/internal/logger"
)

// Log is how WaitLog reads a store's event log.
type Log[E any] struct {
	// Watch returns a channel closed when the log may have grown.
	Watch func() <-chan struct{}
	// Read returns the entries after a seq, oldest first.
	Read func(context.Context, int64) ([]E, error)
	// Seq is an entry's seq.
	Seq func(E) int64
}

// WaitLog returns l's entries after seq after that match (all when match is nil), waiting up to timeout for
// one to arrive, and the last seq it read: entries up to it that didn't match needn't be read again. It returns
// none when the timeout passes first.
func WaitLog[E any](ctx context.Context, l Log[E], after int64, timeout time.Duration, match func(E) bool) ([]E, int64, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		// Watch before reading, so an entry logged between the read and the wait still wakes it.
		woke := l.Watch()
		events, err := l.Read(ctx, after)
		if err != nil {
			return nil, after, err
		}
		if len(events) > 0 {
			after = l.Seq(events[len(events)-1])
		}
		if match != nil {
			events = slices.DeleteFunc(events, func(e E) bool { return !match(e) })
		}
		if len(events) > 0 {
			return events, after, nil
		}
		select {
		case <-woke:
		case <-timer.C:
			return []E{}, after, nil
		case <-ctx.Done():
			return nil, after, ctx.Err()
		}
	}
}

// Startup is where a store's event log stood when following it began: entries up to it are old news.
type Startup struct {
	// seq is the log's last event then, when it could be read; known says whether it was.
	seq   int64
	known bool
	// at is when following began, the boundary when seq is unknown.
	at time.Time
}

// StartupOf reads where the log events stands now, for the store name; a failed read leaves now as the boundary.
func StartupOf[T any](ctx context.Context, name string, events *model.Builder[T], now time.Time) Startup {
	b := Startup{at: Stamp(now)}
	last, err := events.Max[*int64](ctx, "id")
	if err != nil {
		logger.L.Warn(name+": can't read the event log; posts made in the same millisecond as startup may notify", "err", err)
		return b
	}
	b.known = true
	if last != nil {
		b.seq = *last
	}
	return b
}

// Before reports whether the entry seq, logged at, is from before following began.
func (b Startup) Before(seq int64, at time.Time) bool {
	if b.known {
		return seq <= b.seq
	}
	return at.Before(b.at)
}

// Fingerprint is Tables.Fingerprint over rows, whose latest change is in the column updated.
func Fingerprint[T any](ctx context.Context, rows *model.Builder[T], updated string) (string, string, error) {
	ids, err := rows.OrderBy("id").Pluck[string](ctx, "id")
	if err != nil {
		return "", "", err
	}
	latest, err := rows.Max[*time.Time](ctx, updated)
	if err != nil || latest == nil {
		return strings.Join(ids, ","), "", err
	}
	return strings.Join(ids, ","), FormatStamp(*latest), nil
}
