package migrations

import (
	"context"

	"go.laravel.com/db"
)

func importLegacyGuides(ctx context.Context) error {
	err := legacyRows(ctx, "guide_review", `SELECT id, title, intro_md, outro_md, status, agent, imported, created_at, updated_at
		FROM guide_review`, func(user int64, c []any) error {
		return db.Table("guide_reviews").Insert(ctx, db.Values{
			"id": c[0], "user_id": user, "title": c[1], "intro_md": c[2], "outro_md": c[3], "status": c[4], "agent": c[5],
			"imported": c[6], "created_at": legacyTime(c[7]), "updated_at": legacyTime(c[8]),
		})
	})
	if err != nil {
		return err
	}
	err = legacyRows(ctx, "guide_stop", `SELECT review_id, id, position, spec, verdict, comment, reviewed_sha FROM guide_stop`, func(user int64, c []any) error {
		return db.Table("guide_stops").Insert(ctx, db.Values{
			"user_id": user, "review_id": c[0], "stop_id": c[1], "position": c[2], "spec": c[3], "verdict": c[4], "comment": c[5],
			"reviewed_sha": c[6],
		})
	})
	if err != nil {
		return err
	}
	err = legacyRows(ctx, "guide_event", `SELECT seq, review_id, stop_id, kind, data, created_at FROM guide_event ORDER BY seq`, func(user int64, c []any) error {
		return db.Table("guide_events").Insert(ctx, db.Values{
			"id": c[0], "user_id": user, "review_id": c[1], "stop_id": c[2], "kind": c[3], "data": c[4], "created_at": legacyTime(c[5]),
		})
	})
	if err != nil {
		return err
	}
	return legacyRows(ctx, "guide_post", `SELECT review_id, pr, token, state, attempts, url, updated_at FROM guide_post`, func(user int64, c []any) error {
		at := legacyTime(c[6])
		return db.Table("guide_posts").Insert(ctx, db.Values{
			"user_id": user, "review_id": c[0], "pr": c[1], "token": c[2], "state": c[3], "attempts": c[4], "url": c[5],
			"created_at": at, "updated_at": at,
		})
	})
}
