package migrations

import (
	"context"

	"go.laravel.com/db"
)

func importLegacyGrills(ctx context.Context) error {
	err := legacyRows(ctx, "grill_session", `SELECT id, topic, intent, doc, project, status, note, use_subagent, axes, terms, staged,
		visual, visual_html, handled_seq, listen_until, created_at, updated_at, touched_at FROM grill_session`, func(user int64, c []any) error {
		values := db.Values{
			"id": c[0], "user_id": user, "topic": c[1], "intent": c[2], "doc": c[3], "project": c[4], "status": c[5], "note": c[6],
			"use_subagent": c[7], "axes": c[8], "terms": c[9], "staged": c[10], "visual": orJSON(c[11], "{}"), "visual_html": c[12],
			"handled_seq": c[13], "listen_until": nil, "created_at": legacyTime(c[15]), "updated_at": legacyTime(c[16]),
			"touched_at": legacyTime(c[16]),
		}
		if c[14] != "" {
			values["listen_until"] = legacyTime(c[14])
		}
		if c[17] != "" {
			values["touched_at"] = legacyTime(c[17])
		}
		return db.Table("grill_sessions").Insert(ctx, values)
	})
	if err != nil {
		return err
	}
	err = legacyRows(ctx, "grill_question", `SELECT session_id, id, position, spec, status, answer, updated, explore, exploring
		FROM grill_question ORDER BY session_id, position`, func(user int64, c []any) error {
		return db.Table("grill_questions").Insert(ctx, db.Values{
			"user_id": user, "session_id": c[0], "key": c[1], "position": c[2], "spec": c[3], "status": c[4],
			"answer": orJSON(c[5], ""), "updated": c[6], "explore": orJSON(c[7], ""), "exploring": c[8],
		})
	})
	if err != nil {
		return err
	}
	return legacyRows(ctx, "grill_event", `SELECT seq, session_id, thread, kind, data, created_at FROM grill_event ORDER BY seq`, func(user int64, c []any) error {
		return db.Table("grill_events").Insert(ctx, db.Values{
			"id": c[0], "user_id": user, "session_id": c[1], "thread": c[2], "kind": c[3], "data": c[4], "created_at": legacyTime(c[5]),
		})
	})
}

// orJSON is a JSON column the pre-Laravel state database left empty, as empty (NULL when empty is "").
func orJSON(v any, empty string) any {
	if v != "" {
		return v
	}
	if empty == "" {
		return nil
	}
	return empty
}
