package inbox

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/db"
	"app/internal/guide"
	"app/internal/model"
)

func connect(t *testing.T, s *Store) *mcp.ClientSession {
	t.Helper()
	ctx := testCtx(t)
	sqlDB, err := db.Open(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	server := guide.NewMCPServer(guide.NewStore(sqlDB), nil, MCPTools(s))
	st, ct := mcp.NewInMemoryTransports()
	_, err = server.Connect(ctx, st, nil)
	require.NoError(t, err)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, cs.Close()) })
	return cs
}

func call[T any](t *testing.T, cs *mcp.ClientSession, name string, args any) T {
	t.Helper()
	res, err := cs.CallTool(testCtx(t), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.False(t, res.IsError, "%s: %v", name, res.Content)
	var out T
	b, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

func toolError(t *testing.T, cs *mcp.ClientSession, name string, args any) {
	t.Helper()
	res, err := cs.CallTool(testCtx(t), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	assert.True(t, res.IsError, "%s %v should fail", name, args)
}

func TestMCPTools_InboxLoop_AgentPostsWaitsAndCloses(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	ctx := testCtx(t)

	posted := call[postOut](t, cs, "post_inbox_item", post("support:1", "Reply to #1"))
	assert.NotEmpty(t, posted.ID)
	assert.Equal(t, StatusOpen, posted.Status)
	assert.Positive(t, posted.LastSeq)

	r, err := s.Respond(ctx, posted.ID, "send", "Add a sign-off")
	require.NoError(t, err)
	waited := call[waitOut](t, cs, "wait_for_inbox_events", map[string]any{"after_seq": posted.LastSeq, "timeout_seconds": 1})
	require.Len(t, waited.Events, 1)
	e := waited.Events[0]
	assert.Equal(t, KindResponse, e.Kind)
	assert.Equal(t, "send", e.ActionID)
	assert.Equal(t, r.Message, e.Message)
	assert.Contains(t, e.Message, "Add a sign-off")
	assert.Equal(t, r.Seq, waited.LastSeq)

	closed := call[closeOut](t, cs, "close_inbox_item", map[string]any{"key": "support:1", "note": "Sent"})
	assert.Equal(t, closeOut{ID: posted.ID, Status: StatusDone}, closed)
	waited = call[waitOut](t, cs, "wait_for_inbox_events", map[string]any{"after_seq": waited.LastSeq, "timeout_seconds": 1})
	require.Len(t, waited.Events, 1)
	assert.Equal(t, KindClosed, waited.Events[0].Kind)
	assert.Equal(t, "Sent", waited.Events[0].Text)
}

func TestMCPTools_WaitItemFilter_ReturnsOnlyThatItem(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	a := call[postOut](t, cs, "post_inbox_item", post("a", "A"))
	b := call[postOut](t, cs, "post_inbox_item", post("b", "B"))

	waited := call[waitOut](t, cs, "wait_for_inbox_events", map[string]any{"after_seq": 0, "item_id": a.ID, "timeout_seconds": 1})
	require.Len(t, waited.Events, 1)
	assert.Equal(t, a.ID, waited.Events[0].ItemID)
	assert.Equal(t, b.LastSeq, waited.LastSeq)

	toolError(t, cs, "wait_for_inbox_events", map[string]any{"after_seq": 0, "item_id": "nope", "timeout_seconds": 1})
}

func TestMCPTools_WaitTimeout_ReturnsNoEvents(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	posted := call[postOut](t, cs, "post_inbox_item", post("a", "A"))
	waited := call[waitOut](t, cs, "wait_for_inbox_events", map[string]any{"after_seq": posted.LastSeq, "timeout_seconds": 1})
	assert.Empty(t, waited.Events)
	assert.Equal(t, posted.LastSeq, waited.LastSeq)
}

func TestMCPTools_ListFilters_ReturnsMatchingItems(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	call[postOut](t, cs, "post_inbox_item", post("a", "A"))
	nightly := post("b", "B")
	nightly.Source = "Nightly"
	b := call[postOut](t, cs, "post_inbox_item", nightly)
	call[closeOut](t, cs, "close_inbox_item", map[string]any{"id": b.ID})

	all := call[listOut](t, cs, "list_inbox_items", map[string]any{})
	assert.Len(t, all.Items, 2)
	open := call[listOut](t, cs, "list_inbox_items", map[string]any{"status": "open"})
	require.Len(t, open.Items, 1)
	assert.Equal(t, "A", open.Items[0].Title)
	bySource := call[listOut](t, cs, "list_inbox_items", map[string]any{"source": "Nightly"})
	require.Len(t, bySource.Items, 1)
	assert.Equal(t, StatusDone, bySource.Items[0].Status)
	toolError(t, cs, "list_inbox_items", map[string]any{"status": "bogus"})
}

func TestMCPTools_CloseByID_MarksDone(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	posted := call[postOut](t, cs, "post_inbox_item", post("", "A"))
	closed := call[closeOut](t, cs, "close_inbox_item", map[string]any{"id": posted.ID})
	assert.Equal(t, closeOut{ID: posted.ID, Status: StatusDone}, closed)
}

func TestMCPTools_CloseBothOrNeitherRef_ReturnsToolError(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	posted := call[postOut](t, cs, "post_inbox_item", post("k", "A"))
	toolError(t, cs, "close_inbox_item", map[string]any{"id": posted.ID, "key": "k"})
	toolError(t, cs, "close_inbox_item", map[string]any{})
	toolError(t, cs, "close_inbox_item", map[string]any{"id": "nope"})
}

func TestMCPTools_BadPost_ReturnsToolError(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	toolError(t, cs, "post_inbox_item", model.InboxPost{Source: "S", Title: "T", Links: []model.InboxLink{{Label: "x", URL: "javascript:alert(1)"}}})
	toolError(t, cs, "post_inbox_item", model.InboxPost{Source: "S", Title: "T", ReplyCommand: &model.InboxReplyCommand{Argv: []string{"cat"}, Cwd: "rel"}})
	toolError(t, cs, "post_inbox_item", map[string]any{"source": "", "title": "T"})
	items, err := s.List(testCtx(t), "", "")
	require.NoError(t, err)
	assert.Empty(t, items)
}
