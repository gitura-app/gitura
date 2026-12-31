package guide

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/agentsock"
)

func connectClient(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := testCtx(t)
	st, ct := mcp.NewInMemoryTransports()
	_, err := server.Connect(ctx, st, nil)
	require.NoError(t, err)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call[T any](t *testing.T, cs *mcp.ClientSession, name string, args any) (T, *mcp.CallToolResult) {
	t.Helper()
	res, err := cs.CallTool(testCtx(t), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	var out T
	if !res.IsError {
		b, err := json.Marshal(res.StructuredContent)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(b, &out))
	}
	return out, res
}

func TestMCPServer_ReviewLoop_AgentSeesUserActions(t *testing.T) {
	store := newTestStore(t)
	var opened string
	cs := connectClient(t, NewMCPServer(store, func(id string) { opened = id }))
	ctx := testCtx(t)

	ref, res := call[reviewRef](t, cs, "start_review", map[string]any{
		"title": "Stack",
		"stops": []map[string]any{
			{"id": "api", "title": "API", "pr": "acme/api#1", "focus": []map[string]any{{"path": "a.go", "start_line": 10, "end_line": 20}}},
			{"id": "web", "title": "Web", "local": map[string]any{"repo": "acme/web"}},
		},
	})
	require.False(t, res.IsError, res.Content)
	assert.Equal(t, ref.ReviewID, opened)
	assert.Equal(t, 2, ref.Stops)

	require.NoError(t, store.SetVerdict(ctx, ref.ReviewID, "api", "approve", "looks right", ""))
	_, err := store.AddMessage(ctx, ref.ReviewID, "api", "user", "why the retry?")
	require.NoError(t, err)

	got, _ := call[waitOut](t, cs, "wait_for_events", map[string]any{"review_id": ref.ReviewID, "after_seq": ref.LastSeq, "timeout_seconds": 1})
	require.Len(t, got.Events, 2)
	assert.Equal(t, KindVerdict, got.Events[0].Kind)
	assert.Equal(t, KindUserMessage, got.Events[1].Kind)
	assert.Equal(t, "open", got.Status)

	_, res = call[sendMessageOut](t, cs, "send_message", map[string]any{"review_id": ref.ReviewID, "stop_id": "api", "body_md": "Flaky upstream."})
	require.False(t, res.IsError, res.Content)

	review, _ := call[struct {
		Agent    bool
		Messages []struct{ Author, Body string }
	}](t, cs, "get_review", map[string]any{"review_id": ref.ReviewID})
	assert.True(t, review.Agent)
	require.Len(t, review.Messages, 2)
	assert.Equal(t, "agent", review.Messages[1].Author)

	list, _ := call[listOut](t, cs, "list_reviews", map[string]any{})
	assert.Len(t, list.Reviews, 1)
	imported, err := store.Imported(ctx, ref.ReviewID)
	require.NoError(t, err)
	assert.False(t, imported, "stops the agent passed inline are its own")
}

func TestMCPServer_InvalidTour_ReturnsToolError(t *testing.T) {
	cs := connectClient(t, NewMCPServer(newTestStore(t), nil))
	_, res := call[reviewRef](t, cs, "start_review", map[string]any{"title": "x", "stops": []map[string]any{{"id": "a", "title": "a"}}})
	assert.True(t, res.IsError)

	_, res = call[reviewRef](t, cs, "start_review", map[string]any{"tour_path": "relative.json"})
	assert.True(t, res.IsError)

	_, res = call[waitOut](t, cs, "wait_for_events", map[string]any{"review_id": "missing", "after_seq": 0, "timeout_seconds": 1})
	assert.True(t, res.IsError)
}

func TestMCPServer_OverloadedStops_RefusedInlineButNotFromFile(t *testing.T) {
	wall := strings.Repeat("word ", maxShownWords+1)
	half := strings.Repeat("word ", maxShownWords/2+1)
	stop := func(id, notes string, questions ...string) map[string]any {
		return map[string]any{"id": id, "title": id, "pr": "acme/api#1", "notes_md": notes, "questions": questions}
	}
	store := newTestStore(t)
	cs := connectClient(t, NewMCPServer(store, nil))

	_, res := call[reviewRef](t, cs, "start_review", map[string]any{"title": "x", "stops": []map[string]any{
		stop("together", half, half), stop("quiz", "", "a?", "b?", "c?", "d?"), stop("fine", half, "a?"),
		stop("open-fold", "<details open>"+wall+"</details>"),
		stop("summary", "<details><summary>"+wall+"</summary>x</details>"),
		stop("fence", "~~~~md `x`\n~~~html\n<details>"+wall+"</details>\n~~~\n~~~~"), stop("comment", "<!--\n<details>\n-->"+wall+"</details>"),
		stop("indented", "Example:\n\n    <details>"+wall+"</details>"),
	}})
	require.True(t, res.IsError)
	msg := res.Content[0].(*mcp.TextContent).Text
	for _, id := range []string{"together", "quiz", "open-fold", "summary", "fence", "comment", "indented"} {
		assert.Contains(t, msg, id+" (")
	}
	assert.NotContains(t, msg, "fine (")

	folded := "Short.\n\n<details><summary>Tests</summary>\n\n```html\n</details>\n```\n### Output\n    </details>\n\n" + wall + "\n\n</details>"
	ref, res := call[reviewRef](t, cs, "start_review", map[string]any{"title": "x", "stops": []map[string]any{stop("folded", folded, "a?", "b?", "c?")}})
	require.False(t, res.IsError, res.Content)

	_, res = call[addStopsOut](t, cs, "add_stops", map[string]any{"review_id": ref.ReviewID, "stops": []map[string]any{stop("late", wall)}})
	require.True(t, res.IsError)
	assert.Contains(t, res.Content[0].(*mcp.TextContent).Text, "late (")

	tour, err := json.Marshal(map[string]any{"version": 1, "title": "Shared", "stops": []map[string]any{stop("wall", wall)}})
	require.NoError(t, err)
	_, res = call[reviewRef](t, cs, "start_review", map[string]any{"tour_json": string(tour)})
	assert.False(t, res.IsError, "a shared tour opens as its author wrote it")
}

func TestMCPServer_TourPath_LoadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tour.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"title":"Shared","stops":[{"id":"a","title":"a","pr":"acme/api#3"}]}`), 0o600))
	store := newTestStore(t)
	cs := connectClient(t, NewMCPServer(store, nil))
	ref, res := call[reviewRef](t, cs, "start_review", map[string]any{"tour_path": path})
	require.False(t, res.IsError, res.Content)
	r, err := store.Get(testCtx(t), ref.ReviewID)
	require.NoError(t, err)
	assert.Equal(t, "Shared", r.Title)
	imported, err := store.Imported(testCtx(t), ref.ReviewID)
	require.NoError(t, err)
	assert.True(t, imported, "a tour read from a file chose its local paths, whoever opens it")
}

func TestBridge_RunningServer_CarriesSession(t *testing.T) {
	// Unix socket paths are capped near 108 bytes, so t.TempDir() can be too long.
	dir, err := os.MkdirTemp("", "gsock")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s", "mcp.sock")

	ln, err := agentsock.Listen(path)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(testCtx(t))
	t.Cleanup(cancel)
	go agentsock.Serve(ctx, ln, NewMCPServer(newTestStore(t), nil))

	_, err = agentsock.Listen(path)
	assert.Error(t, err, "a second listener must not steal the socket")
	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}

	clientIn, bridgeOut := io.Pipe()
	bridgeIn, clientOut := io.Pipe()
	go func() {
		_ = agentsock.Bridge(path, bridgeIn, bridgeOut, func() (<-chan error, error) { t.Error("launch called while serving"); return nil, nil }, time.Second)
		_ = bridgeOut.Close()
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, &mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	require.NoError(t, err)
	defer func() { _ = cs.Close() }()
	list, res := call[listOut](t, cs, "list_reviews", map[string]any{})
	require.False(t, res.IsError, res.Content)
	assert.Empty(t, list.Reviews)
}
