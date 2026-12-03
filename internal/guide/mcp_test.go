package guide

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
)

func connectClient(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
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
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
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
	ctx := context.Background()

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

func TestMCPServer_TourPath_LoadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tour.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"title":"Shared","stops":[{"id":"a","title":"a","pr":"acme/api#3"}]}`), 0o600))
	store := newTestStore(t)
	cs := connectClient(t, NewMCPServer(store, nil))
	ref, res := call[reviewRef](t, cs, "start_review", map[string]any{"tour_path": path})
	require.False(t, res.IsError, res.Content)
	r, err := store.Get(context.Background(), ref.ReviewID)
	require.NoError(t, err)
	assert.Equal(t, "Shared", r.Title)
	imported, err := store.Imported(context.Background(), ref.ReviewID)
	require.NoError(t, err)
	assert.True(t, imported, "a tour read from a file chose its local paths, whoever opens it")
}

func TestBridge_RunningServer_CarriesSession(t *testing.T) {
	// Unix socket paths are capped near 108 bytes, so t.TempDir() can be too long.
	dir, err := os.MkdirTemp("", "gsock")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s", "mcp.sock")

	ln, err := Listen(path)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go Serve(ctx, ln, NewMCPServer(newTestStore(t), nil))

	_, err = Listen(path)
	assert.Error(t, err, "a second listener must not steal the socket")
	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}

	clientIn, bridgeOut := io.Pipe()
	bridgeIn, clientOut := io.Pipe()
	go func() {
		_ = Bridge(path, bridgeIn, bridgeOut, func() (<-chan error, error) { t.Error("launch called while serving"); return nil, nil }, time.Second)
		_ = bridgeOut.Close()
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, &mcp.IOTransport{Reader: clientIn, Writer: clientOut}, nil)
	require.NoError(t, err)
	defer func() { _ = cs.Close() }()
	list, res := call[listOut](t, cs, "list_reviews", map[string]any{})
	require.False(t, res.IsError, res.Content)
	assert.Empty(t, list.Reviews)
}

func TestBridge_StdinEnds_DeliversPendingReply(t *testing.T) {
	dir, err := os.MkdirTemp("", "gsock")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "mcp.sock")
	ln, err := Listen(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = io.ReadAll(conn)
		time.Sleep(50 * time.Millisecond)
		_, _ = conn.Write([]byte("reply"))
	}()

	var out bytes.Buffer
	require.NoError(t, Bridge(path, strings.NewReader("request"), &out, func() (<-chan error, error) { return nil, nil }, time.Second))
	assert.Equal(t, "reply", out.String())
}

func TestBridge_NothingListening_LaunchesThenFails(t *testing.T) {
	dir, err := os.MkdirTemp("", "gsock")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	launched := false
	err = Bridge(filepath.Join(dir, "none.sock"), nil, io.Discard, func() (<-chan error, error) { launched = true; return nil, nil }, 300*time.Millisecond)
	assert.True(t, launched)
	assert.ErrorContains(t, err, "did not start listening")
}

func TestBridge_LaunchedAppExits_FailsWithoutWaiting(t *testing.T) {
	dir, err := os.MkdirTemp("", "gsock")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	exited := make(chan error, 1)
	exited <- nil
	start := time.Now()
	err = Bridge(filepath.Join(dir, "none.sock"), nil, io.Discard, func() (<-chan error, error) { return exited, nil }, 30*time.Second)
	assert.ErrorContains(t, err, "exited without listening")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestSocketPath_NoRuntimeDirEnv_UsesTheUsersRunDir(t *testing.T) {
	runDir := fmt.Sprintf("/run/user/%d", os.Getuid())
	if runtime.GOOS != "linux" || !isDir(runDir) {
		t.Skip("needs a Linux session with " + runDir)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	path, err := SocketPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(runDir, "gitura", "mcp.sock"), path)
}
