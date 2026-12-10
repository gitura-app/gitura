package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGrillTables(ctx context.Context) error {
	err := schema.Create(ctx, "grill_sessions", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Text("topic")
		table.Text("intent").Default("")
		table.Text("doc")
		table.Text("project")
		table.String("status").Default("open")
		table.Text("note").Default("")
		table.Boolean("use_subagent").Default(true)
		table.JSON("axes")
		table.JSON("terms")
		table.JSON("staged")
		table.JSON("visual")
		table.Text("visual_html").Default("")
		table.BigInteger("handled_seq").Default(0)
		table.Timestamp("listen_until").Nullable()
		table.Timestamps()
		table.Timestamp("touched_at")

		table.Index("user_id", "updated_at")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "grill_questions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("session_id")
		table.Foreign("session_id").References("grill_sessions", "id").CascadeOnDelete()
		table.String("key")
		table.Integer("position")
		table.JSON("spec")
		table.String("status").Default("open")
		table.JSON("answer").Nullable()
		table.Boolean("updated").Default(false)
		table.JSON("explore").Nullable()
		table.Boolean("exploring").Default(false)

		table.Unique("session_id", "key")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "grill_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("session_id")
		table.Foreign("session_id").References("grill_sessions", "id").CascadeOnDelete()
		table.String("thread").Default("")
		table.String("kind")
		table.JSON("data")
		table.Timestamp("created_at")

		table.Index("user_id", "id")
		table.Index("session_id", "id")
	})
}
