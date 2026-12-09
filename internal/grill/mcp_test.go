package grill

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/guide"
	"app/internal/model"
	"app/internal/testdb"
)

func connect(t *testing.T, s *Store, open func(string)) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	_, user := testdb.Context(t)
	server := guide.NewMCPServer(guide.NewStore(user), nil, MCPTools(s, open))
	st, ct := mcp.NewInMemoryTransports()
	_, err := server.Connect(ctx, st, nil)
	require.NoError(t, err)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call[T any](t *testing.T, cs *mcp.ClientSession, name string, args any) T {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.False(t, res.IsError, "%s: %v", name, res.Content)
	var out T
	b, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

func TestMCPTools_GrillLoop_AgentSeesSendsAndFinishes(t *testing.T) {
	s := newTestStore(t)
	var opened string
	cs := connect(t, s, func(id string) { opened = id })
	ctx := context.Background()
	project := t.TempDir()

	started := call[startOut](t, cs, "start_grill", map[string]any{
		"topic": "Habits", "intent": "Track habits.", "project": project, "doc": "docs/habits.md",
		"questions": []model.GrillQuestionSpec{question("q1", 1, "A")},
	})
	assert.Equal(t, started.GrillID, opened)
	assert.Equal(t, "docs/habits.md", started.Doc)

	require.NoError(t, s.Stage(ctx, started.GrillID, model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "accept"}}))
	require.NoError(t, s.Send(ctx, started.GrillID, false))
	waited := call[waitOut](t, cs, "wait_for_grill_events", map[string]any{"grill_id": started.GrillID, "after_seq": started.LastSeq, "timeout_seconds": 1})
	require.Len(t, waited.Sends, 1)
	assert.Equal(t, ActionAnswer, waited.Sends[0].Actions[0].Type)

	updated := call[updateOut](t, cs, "update_grill", map[string]any{
		"grill_id": started.GrillID, "questions": []model.GrillQuestionSpec{withDeps(question("q2", 2, "B"), "q1")},
	})
	assert.Equal(t, updateOut{Questions: 2, Open: 1}, updated)

	html := filepath.Join(t.TempDir(), "visual.html")
	require.NoError(t, os.WriteFile(html, []byte("<p>hi</p>"), 0o600))
	visual := call[setVisualOut](t, cs, "set_visual", map[string]any{"grill_id": started.GrillID, "kind": "prototype", "html_path": html, "note": "v1"})
	assert.Equal(t, 1, visual.Version)

	got := call[model.GrillSession](t, cs, "get_grill", map[string]any{"grill_id": started.GrillID})
	assert.Empty(t, got.Visual.HTML)
	assert.Equal(t, 1, got.Visual.Version)

	finished := call[finishOut](t, cs, "finish_grill", map[string]any{"grill_id": started.GrillID})
	assert.Equal(t, filepath.Join(project, "docs", "habits.md"), finished.Doc)
	list := call[listOut](t, cs, "list_grills", map[string]any{})
	require.Len(t, list.Grills, 1)
	assert.Equal(t, "finished", list.Grills[0].Status)
}

func TestMCPTools_BadInput_ReturnsToolError(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s, nil)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "start_grill", Arguments: map[string]any{"topic": "x", "project": "relative"}})
	require.NoError(t, err)
	assert.True(t, res.IsError)
	res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "set_visual", Arguments: map[string]any{"grill_id": "nope", "html_path": "rel.html"}})
	require.NoError(t, err)
	assert.True(t, res.IsError)
}
