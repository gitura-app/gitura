package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGuideTables(ctx context.Context) error {
	err := schema.Create(ctx, "guide_reviews", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Text("title")
		table.Text("intro_md").Default("")
		table.Text("outro_md").Default("")
		table.String("status").Default("open")
		table.Boolean("agent").Default(false)
		table.Boolean("imported").Default(false)
		table.Timestamps()

		table.Index("user_id", "updated_at")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "guide_stops", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("review_id")
		table.Foreign("review_id").References("guide_reviews", "id").CascadeOnDelete()
		table.String("stop_id")
		table.Integer("position")
		table.JSON("spec")
		table.String("verdict").Default("")
		table.Text("comment").Default("")
		table.String("reviewed_sha").Default("")

		table.Unique("review_id", "stop_id")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "guide_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("review_id")
		table.Foreign("review_id").References("guide_reviews", "id").CascadeOnDelete()
		table.String("stop_id").Default("")
		table.String("kind")
		table.JSON("data")
		table.Timestamp("created_at")

		table.Index("user_id", "id")
		table.Index("review_id", "id")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "guide_posts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("review_id")
		table.Foreign("review_id").References("guide_reviews", "id").CascadeOnDelete()
		table.String("pr")
		table.String("token").Default("")
		table.String("state")
		table.JSON("attempts")
		table.Text("url").Default("")
		table.Timestamps()

		table.Unique("review_id", "pr")
	})
}
