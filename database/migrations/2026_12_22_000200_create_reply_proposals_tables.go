package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createReplyProposalsTables(ctx context.Context) error {
	err := schema.Create(ctx, "reply_proposals", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("account").Length(100).Default("")
		table.String("source").Length(300)
		table.String("owner")
		table.String("repo")
		table.Integer("number")
		table.String("pr")
		table.BigInteger("thread_id")
		// MySQL's TEXT holds 64 KB, less than GitHub's 65536 characters can take.
		table.MediumText("body")
		table.Text("note")
		table.Boolean("resolve").Default(false)
		table.String("status").Default("open")
		table.Text("url")
		table.Text("error")
		table.String("claim_token").Default("")
		table.Timestamp("claimed_at").Nullable()
		table.Timestamps()

		table.Index("user_id", "created_at")
		table.Index("user_id", "updated_at")
		table.Index("user_id", "status")
		table.Index("user_id", "pr", "created_at")
	})
	if err != nil {
		return err
	}
	// A thread has one proposal per account that is not finished; the schema builder has no partial index. MySQL has none
	// either, so it indexes an expression that is NULL for the rows the partial index leaves out.
	liveKey := `CREATE UNIQUE INDEX reply_proposals_live_key ON reply_proposals (user_id, account, pr, thread_id) WHERE status IN ('open', 'posting')`
	if db.From(ctx).Dialect() == db.MySQL {
		liveKey = "CREATE UNIQUE INDEX reply_proposals_live_key ON reply_proposals (user_id, account, pr, (CASE WHEN status IN ('open', 'posting') THEN thread_id END))"
	}
	if _, err := db.Exec(ctx, liveKey); err != nil {
		return err
	}
	err = schema.Create(ctx, "reply_attempts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("account").Length(100).Default("")
		table.String("pr")
		table.BigInteger("thread_id")
		table.String("proposal_id")
		table.MediumText("body")
		table.Timestamp("started_at")

		table.Index("user_id", "pr", "thread_id")
	})
	if err != nil {
		return err
	}
	return schema.Create(ctx, "reply_proposal_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("account").Length(100).Default("")
		table.String("proposal_id")
		table.Foreign("proposal_id").References("reply_proposals", "id").CascadeOnDelete()
		table.String("kind")
		table.String("source").Length(300)
		table.String("owner")
		table.String("repo")
		table.Integer("number")
		table.BigInteger("thread_id")
		table.MediumText("body")
		table.Text("error")
		table.Text("url")
		table.Timestamp("created_at")

		table.Index("user_id", "id")
		table.Index("proposal_id")
	})
}
