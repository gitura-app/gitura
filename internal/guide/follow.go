package guide

import (
	"context"
	"strings"
	"time"

	"app/internal/agentstore"

	"go.laravel.com/db"
)

func guideTables(s *Store) agentstore.Tables {
	return agentstore.Tables{
		Fingerprint: func(ctx context.Context) (string, string, error) {
			ids, err := s.reviews().OrderBy("id").Pluck[string](ctx, "id")
			if err != nil {
				return "", "", err
			}
			latest, err := s.reviews().Max[*time.Time](ctx, "updated_at")
			if err != nil || latest == nil {
				return strings.Join(ids, ","), "", err
			}
			return strings.Join(ids, ","), agentstore.FormatStamp(*latest), nil
		},
		UpdatedAfter: func(ctx context.Context, after string) ([]string, error) {
			t, err := agentstore.ParseStamp(after)
			if err != nil {
				return nil, err
			}
			return s.reviews().WhereGt("updated_at", t).Pluck[string](ctx, "id")
		},
		ChangesAfter: func(ctx context.Context, seq int64) ([]agentstore.Change, error) {
			return db.Table("guide_events").
				Select("review_id as id").
				SelectRaw("max(id) as seq").
				WhereEq("user_id", s.user).
				WhereGt("id", seq).
				GroupBy("review_id").
				Get[agentstore.Change](ctx)
		},
	}
}

// Follow reports, like its own, the review changes other processes sharing the database make: the
// MCP-serving window's agent, or a reviewer in a --new-window instance. See agentstore.FollowTables.
func (s *Store) Follow(ctx context.Context, every time.Duration) {
	agentstore.FollowTables(ctx, every, "guide", guideTables(s), s.changed)
}
