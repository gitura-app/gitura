package migrations_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	legacydb "app/internal/db"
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
