package migrations_test

import (
	"database/sql"
	_ "embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/model"
	"app/internal/testdb"
)

// legacySchema is the pre-Laravel desktop's state.db schema, which the importLegacy* migrations read.
//
//go:embed testdata/schema.sql
var legacySchema string

// legacyStateDB creates cache/gitura/state.db with the pre-Laravel schema, where the new database's migrations
// look for it.
func legacyStateDB(t *testing.T, cache string) *sql.DB {
	t.Helper()
	dir := filepath.Join(cache, "gitura")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	sqlDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "state.db")))
	require.NoError(t, err)
	_, err = sqlDB.Exec(legacySchema)
	require.NoError(t, err)
	return sqlDB
}

func TestImportLegacyInbox_StateDBBeside_MovesItemsToTheLocalUser(t *testing.T) {
	cache := t.TempDir()
	sqlDB := legacyStateDB(t, cache)
	_, err := sqlDB.Exec(`INSERT INTO inbox_item (id, key, source, title, links, actions, allow_reply, created_at, updated_at)
		VALUES ('it-1', 'k', 'S', 'T', '[]', '[{"id":"go","label":"Go"}]', 1, '2026-01-02T03:04:05.000Z', '2026-01-02T03:04:05.000Z')`)
	require.NoError(t, err)
	var seq int64
	require.NoError(t, sqlDB.QueryRow(`INSERT INTO inbox_event (item_id, kind, data, created_at)
		VALUES ('it-1', 'posted', '{}', '2026-01-02T03:04:05.000Z') RETURNING seq`).Scan(&seq))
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

func TestAddOriginToInboxItems_ItemFromBefore_HasNoneUntilReposted(t *testing.T) {
	cache := t.TempDir()
	sqlDB := legacyStateDB(t, cache)
	_, err := sqlDB.Exec(`INSERT INTO inbox_item (id, key, source, title, links, actions, allow_reply, created_at, updated_at)
		VALUES ('it-1', 'k', 'S', 'T', '[]', '[]', 1, '2026-01-02T03:04:05.000Z', '2026-01-02T03:04:05.000Z')`)
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	ctx, user := testdb.ContextIn(t, filepath.Join(cache, "gitura"))
	s := inbox.NewStore(user)
	it, err := s.Get(ctx, "it-1")
	require.NoError(t, err)
	assert.Empty(t, it.Repo)
	assert.Nil(t, it.Session)

	session := &model.InboxSession{App: "t3", ID: "thr_1"}
	it, _, err = s.Post(ctx, model.InboxPost{Key: "k", Source: "S", Title: "T", Repo: "acme/api", Session: session})
	require.NoError(t, err)
	assert.Equal(t, "it-1", it.ID)
	assert.Equal(t, "acme/api", it.Repo)
	assert.Equal(t, session, it.Session)
}

func TestImportLegacyGuides_StateDBBeside_MovesReviewsToTheLocalUser(t *testing.T) {
	cache := t.TempDir()
	sqlDB := legacyStateDB(t, cache)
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
