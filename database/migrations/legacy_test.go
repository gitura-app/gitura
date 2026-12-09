package migrations_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	legacydb "app/internal/db"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/testdb"
)

func TestImportLegacyInbox_StateDBBeside_MovesItemsToTheLocalUser(t *testing.T) {
	cache := t.TempDir()
	sqlDB, err := legacydb.Open(cache)
	require.NoError(t, err)
	q := legacydb.New(sqlDB)
	ctx := context.Background()
	require.NoError(t, q.InsertInboxItem(ctx, legacydb.InsertInboxItemParams{
		ID: "it-1", Key: "k", Source: "S", Title: "T", Links: "[]", Actions: `[{"id":"go","label":"Go"}]`, AllowReply: true,
		CreatedAt: "2026-01-02T03:04:05.000Z", UpdatedAt: "2026-01-02T03:04:05.000Z",
	}))
	seq, err := q.InsertInboxEvent(ctx, legacydb.InsertInboxEventParams{ItemID: "it-1", Kind: "posted", Data: "{}", CreatedAt: "2026-01-02T03:04:05.000Z"})
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	ctx, user := testdb.ContextIn(t, filepath.Join(cache, "gitura"))
	it, err := inbox.NewStore(user).Get(ctx, "it-1")

	require.NoError(t, err)
	assert.Equal(t, "T", it.Title)
	assert.Equal(t, "go", it.Actions[0].ID)
	assert.Nil(t, it.ReplyCommand)
	assert.Equal(t, "2026-01-02T03:04:05.000Z", it.CreatedAt)
	require.Len(t, it.Events, 1)
	assert.Equal(t, seq, it.Events[0].Seq)
}

func TestImportLegacyGuides_StateDBBeside_MovesReviewsToTheLocalUser(t *testing.T) {
	cache := t.TempDir()
	sqlDB, err := legacydb.Open(cache)
	require.NoError(t, err)
	at := "2026-01-02T03:04:05.000Z"
	for _, stmt := range []string{
		`INSERT INTO guide_review (id, title, agent, created_at, updated_at) VALUES ('g-1', 'Stack', 1, '` + at + `', '` + at + `')`,
		`INSERT INTO guide_stop (review_id, id, position, spec, verdict, reviewed_sha) VALUES ('g-1', 'a', 0, '{"id":"a","title":"A","pr":"acme/api#1"}', 'approve', 'h1')`,
		`INSERT INTO guide_event (review_id, stop_id, kind, data, created_at) VALUES ('g-1', 'a', 'user_message', '{"body":"hi"}', '` + at + `')`,
		`INSERT INTO guide_post (review_id, pr, state, attempts, url, updated_at) VALUES ('g-1', 'acme/api#1', 'posted', '[]', 'https://github.com/acme/api/pull/1#r', '` + at + `')`,
	} {
		_, err := sqlDB.Exec(stmt)
		require.NoError(t, err)
	}
	require.NoError(t, sqlDB.Close())

	ctx, user := testdb.ContextIn(t, filepath.Join(cache, "gitura"))
	s := guide.NewStore(user)
	r, err := s.Get(ctx, "g-1")

	require.NoError(t, err)
	assert.Equal(t, "Stack", r.Title)
	assert.True(t, r.Agent)
	assert.Equal(t, at, r.CreatedAt)
	require.Len(t, r.Stops, 1)
	assert.Equal(t, "acme/api#1", r.Stops[0].PR)
	assert.Equal(t, "approve", r.Stops[0].Verdict)
	require.Len(t, r.Messages, 1)
	assert.Equal(t, "hi", r.Messages[0].Body)
	shas, err := s.ReviewedSHAs(ctx, "g-1")
	require.NoError(t, err)
	assert.Equal(t, "h1", shas["a"])
	_, _, _, err = s.ClaimPost(ctx, "g-1", "acme/api#1")
	assert.ErrorContains(t, err, "already posted", "the post's claim moves with the review")
}
