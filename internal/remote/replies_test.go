package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestStripReply_WithCommand_TakesItOutAndSetsBridgeReply(t *testing.T) {
	args, cmd, err := StripReply(json.RawMessage(`{"title":"T","reply_command":{"argv":["t3","send","-"],"cwd":"/tmp"}}`))
	require.NoError(t, err)
	assert.Equal(t, &model.InboxReplyCommand{Argv: []string{"t3", "send", "-"}, Cwd: "/tmp"}, cmd)
	assert.JSONEq(t, `{"title":"T","bridge_reply":true}`, string(args))
}

func TestStripReply_NoCommand_LeavesTheArguments(t *testing.T) {
	in := json.RawMessage(`{"title":"T","reply_command":null}`)
	args, cmd, err := StripReply(in)
	require.NoError(t, err)
	assert.Nil(t, cmd)
	assert.Equal(t, in, args)
}

func TestStripReply_InvalidCommand_ValidationError(t *testing.T) {
	_, _, err := StripReply(json.RawMessage(`{"reply_command":{"argv":["x"],"cwd":"relative"}}`))
	assert.ErrorContains(t, err, "validation: reply_command.cwd")
}

// reportServer records the results a bridge reports, and the runs it starts; stopped refuses starts as for
// a reply the user stopped while it was queued.
type reportServer struct {
	*httptest.Server
	mu      sync.Mutex
	got     []map[string]any
	starts  int
	stopped bool
	down    bool
}

func newReportServer(t *testing.T) *reportServer {
	s := &reportServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer at", r.Header.Get("Authorization"))
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.URL.Path == "/mcp/replies/start" {
			s.starts++
			if s.stopped {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		} else {
			s.got = append(s.got, body)
			if s.down {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(s.Close)
	return s
}

func newTestReplies(t *testing.T, srv *reportServer) *replies {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	live := func(context.Context) (map[string]bool, error) { return map[string]bool{"item-1": true}, nil }
	r, err := newReplies(context.Background(), srv.URL+"/mcp", func(context.Context) (string, error) { return "at", nil }, live, srv.Client())
	require.NoError(t, err)
	return r
}

func posted(id string) *mcp.CallToolResult {
	return &mcp.CallToolResult{StructuredContent: map[string]any{"id": id, "status": "open"}}
}

func TestKeep_Command_SavedOnlyForThisUserAndRemovedByARepostWithout(t *testing.T) {
	r := newTestReplies(t, newReportServer(t))
	cmd := &model.InboxReplyCommand{Argv: []string{"cat"}}
	require.NoError(t, r.keep(posted("item-1"), cmd))

	got, err := r.command("item-1")
	require.NoError(t, err)
	assert.Equal(t, *cmd, got)
	info, err := os.Stat(filepath.Join(r.dir, "items", "item-1.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(filepath.Join(r.dir, "items"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())

	require.NoError(t, r.keep(posted("item-1"), nil))
	_, err = r.command("item-1")
	assert.ErrorContains(t, err, "keeps no reply command")
}

func TestKeep_UnsafeItemID_Refused(t *testing.T) {
	r := newTestReplies(t, newReportServer(t))
	assert.Error(t, r.keep(posted("../../evil"), &model.InboxReplyCommand{Argv: []string{"cat"}}))
	_, err := r.command("../x")
	assert.Error(t, err)
}

func TestHandle_Response_RunsTheKeptCommandWithTheMessageAndReports(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	out := filepath.Join(t.TempDir(), "out")
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"sh", "-c", `cat > "$0"; echo ok`, out}}))

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-1", Message: "the answer"})

	b, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "the answer", string(b))
	require.Len(t, srv.got, 1)
	assert.Equal(t, map[string]any{"id": float64(7), "exit_code": float64(0), "cancelled": false, "stdout": "ok\n", "stderr": ""}, srv.got[0])
	assert.NoFileExists(t, filepath.Join(r.dir, "runs", "7.json"), "the journal goes once the server has the result")
}

func TestHandle_RunAlreadyFinished_ReportsAgainWithoutRunning(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	out := filepath.Join(t.TempDir(), "out")
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"sh", "-c", `echo again >> "$0"`, out}}))
	require.NoError(t, writeFile(filepath.Join(r.dir, "runs", "7.json"), journal{Result: &model.RunResult{ExitCode: 0, Stdout: "first"}}))

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-1"})

	assert.NoFileExists(t, out)
	require.Len(t, srv.got, 1)
	assert.Equal(t, "first", srv.got[0]["stdout"])
}

func TestHandle_BridgeDiedMidRun_ReportsFailureWithoutRunning(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	out := filepath.Join(t.TempDir(), "out")
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"sh", "-c", `echo again >> "$0"`, out}}))
	require.NoError(t, writeFile(filepath.Join(r.dir, "runs", "7.json"), journal{}))

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-1"})

	assert.NoFileExists(t, out)
	require.Len(t, srv.got, 1)
	assert.Equal(t, float64(-1), srv.got[0]["exit_code"])
	assert.Contains(t, srv.got[0]["stderr"], "not run again")
}

func TestHandle_ReportFails_KeepsTheResultForTheNextDelivery(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	srv.down = true
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"true"}}))

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-1"})

	var j journal
	require.NoError(t, readFile(filepath.Join(r.dir, "runs", "7.json"), &j))
	require.NotNil(t, j.Result)
	assert.Equal(t, 0, j.Result.ExitCode)
}

func TestHandle_UnknownItem_ReportsWhy(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-9"})

	require.Len(t, srv.got, 1)
	assert.Contains(t, srv.got[0]["stderr"], "keeps no reply command for item item-9")
}

func TestLockFile_NoWaitWhileHeld_Refused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "poll.lock")
	unlock, held, err := lockFile(path, false)
	require.NoError(t, err)
	require.True(t, held)

	_, held, err = lockFile(path, false)
	require.NoError(t, err)
	assert.False(t, held)

	unlock()
	again, held, err := lockFile(path, false)
	require.NoError(t, err)
	assert.True(t, held)
	again()
}

func TestSweep_DoneItems_CommandsDeletedLiveAndNewOnesKept(t *testing.T) {
	r := newTestReplies(t, newReportServer(t))
	cmd := &model.InboxReplyCommand{Argv: []string{"cat"}}
	require.NoError(t, r.keep(posted("item-1"), cmd))
	require.NoError(t, r.keep(posted("item-2"), cmd))
	old := time.Now().Add(-time.Hour)
	for _, id := range []string{"item-1", "item-2"} {
		require.NoError(t, os.Chtimes(filepath.Join(r.dir, "items", id+".json"), old, old))
	}
	require.NoError(t, r.keep(posted("item-3"), cmd))
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(r.dir, "items", "item-3.json"), future, future))

	require.NoError(t, r.sweep(context.Background()))

	assert.FileExists(t, filepath.Join(r.dir, "items", "item-1.json"), "a live item keeps its command")
	assert.NoFileExists(t, filepath.Join(r.dir, "items", "item-2.json"), "a done item's command goes")
	assert.FileExists(t, filepath.Join(r.dir, "items", "item-3.json"), "a command kept after the list was read stays")
}

func TestHandle_StoppedWhileQueued_NeitherRunsNorReports(t *testing.T) {
	srv := newReportServer(t)
	srv.stopped = true
	r := newTestReplies(t, srv)
	out := filepath.Join(t.TempDir(), "out")
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"touch", out}}))

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-1"})

	assert.Equal(t, 1, srv.starts)
	assert.NoFileExists(t, out)
	assert.Empty(t, srv.got)
	assert.NoFileExists(t, filepath.Join(r.dir, "runs", "7.json"))
}

func TestHandle_StartedByADeadBridgeWithoutJournal_ReportsWithoutRunning(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	out := filepath.Join(t.TempDir(), "out")
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"touch", out}}))

	r.handle(context.Background(), reply{ID: 7, ItemID: "item-1", Started: true})

	assert.Zero(t, srv.starts)
	assert.NoFileExists(t, out)
	require.Len(t, srv.got, 1)
	assert.Contains(t, srv.got[0]["stderr"], "respond again to run it")
}

func TestStart_StopForARunningReply_StopsTheCommand(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"sleep", "30"}}))
	ctx := context.Background()

	require.True(t, r.start(ctx, reply{ID: 7, ItemID: "item-1"}))
	require.Eventually(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.running[7] != nil
	}, 5*time.Second, 10*time.Millisecond)
	assert.False(t, r.start(ctx, reply{ID: 7, ItemID: "item-1", Started: true, Stop: true}))
	r.runs.Wait()

	require.Len(t, srv.got, 1)
	assert.Equal(t, true, srv.got[0]["cancelled"])
}

func TestRun_BridgeShutDown_StopsTheCommandAndReportsWhy(t *testing.T) {
	srv := newReportServer(t)
	r := newTestReplies(t, srv)
	kill, stop := context.WithCancel(context.Background())
	r.kill = kill
	require.NoError(t, r.keep(posted("item-1"), &model.InboxReplyCommand{Argv: []string{"sleep", "30"}}))

	require.True(t, r.start(context.Background(), reply{ID: 7, ItemID: "item-1"}))
	require.Eventually(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.running[7] != nil
	}, 5*time.Second, 10*time.Millisecond)
	stop()
	r.runs.Wait()

	require.Len(t, srv.got, 1)
	assert.Contains(t, srv.got[0]["stderr"], "The bridge was shut down")
}
