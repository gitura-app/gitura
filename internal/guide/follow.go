package guide

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/internal/logger"
)

// Tables is how FollowTables reads where a store's tables stand.
type Tables struct {
	// Fingerprint returns the sorted, joined IDs of every row and the latest updated_at among them.
	Fingerprint func(context.Context) (ids, updated string, err error)
	// UpdatedAfter returns the IDs of rows whose updated_at is after the given time.
	UpdatedAfter func(context.Context, string) ([]string, error)
	// ChangesAfter returns the IDs with events after the given seq, with each one's latest seq.
	ChangesAfter func(context.Context, int64) ([]Change, error)
}

// Change is an ID with events up to Seq.
type Change struct {
	ID  string
	Seq int64
}

func guideTables(s *Store) Tables {
	return Tables{
		Fingerprint: func(ctx context.Context) (string, string, error) {
			ids, err := s.reviews().OrderBy("id").Pluck[string](ctx, "id")
			if err != nil {
				return "", "", err
			}
			latest, err := s.reviews().Max[*time.Time](ctx, "updated_at")
			if err != nil || latest == nil {
				return strings.Join(ids, ","), "", err
			}
			return strings.Join(ids, ","), format(*latest), nil
		},
		UpdatedAfter: func(ctx context.Context, after string) ([]string, error) {
			t := time.Time{}
			if after != "" {
				var err error
				if t, err = time.Parse(timeLayout, after); err != nil {
					return nil, err
				}
			}
			return s.reviews().WhereGt("updated_at", t).Pluck[string](ctx, "id")
		},
		ChangesAfter: func(ctx context.Context, seq int64) ([]Change, error) {
			return db.Table("guide_events").
				Select("review_id as id").
				SelectRaw("max(id) as seq").
				WhereEq("user_id", s.user).
				WhereGt("id", seq).
				GroupBy("review_id").
				Get[Change](ctx)
		},
	}
}

// Follow reports, like its own, the review changes other processes sharing the database make: the
// MCP-serving window's agent, or a reviewer in a --new-window instance. See FollowTables.
func (s *Store) Follow(ctx context.Context, every time.Duration) {
	FollowTables(ctx, every, "guide", guideTables(s), s.changed)
}

// FollowTables reports to changed the rows of t other processes change, and "" when rows are added or
// deleted. It returns once it has read where the tables stand, so it reports every change made after that,
// polling every interval in the background until ctx ends. Polling continues even when that first read fails.
func FollowTables(ctx context.Context, every time.Duration, name string, t Tables, changed func(string)) {
	var seen followed
	if err := seen.poll(ctx, t, func(string) {}); err != nil {
		// Polling goes on: a database busy at launch mustn't hide other windows' changes all session. The
		// first poll that works then reports every row once.
		logger.L.Warn(name+": can't read where other windows' changes stand yet", "err", err)
	}
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			_ = seen.poll(ctx, t, changed)
		}
	}()
}

// followed is how far FollowTables has seen the tables.
type followed struct {
	seq     int64
	ids     string
	updated string
}

// poll reports to changed each row with events or an updated_at newer than f, and "" when rows were
// added or deleted, then moves f up to now.
func (f *followed) poll(ctx context.Context, t Tables, changed func(string)) error {
	ids, updated, err := t.Fingerprint(ctx)
	if err != nil {
		return err
	}
	touched := map[string]bool{}
	if updated > f.updated {
		// shortcut: rows touched in the same millisecond as the last one seen are missed; events still cover them.
		rows, err := t.UpdatedAfter(ctx, f.updated)
		if err != nil {
			return err
		}
		for _, id := range rows {
			touched[id] = true
		}
	}
	events, err := t.ChangesAfter(ctx, f.seq)
	if err != nil {
		return err
	}
	for _, c := range events {
		f.seq = max(f.seq, c.Seq)
		touched[c.ID] = true
	}
	if ids != f.ids {
		touched[""] = true
	}
	f.ids, f.updated = ids, max(f.updated, updated)
	for id := range touched {
		changed(id)
	}
	return nil
}
