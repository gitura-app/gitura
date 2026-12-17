package agentsock

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/fsutil"
)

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
	if runtime.GOOS != "linux" || !fsutil.IsDir(runDir) {
		t.Skip("needs a Linux session with " + runDir)
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	path, err := SocketPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(runDir, "gitura", "mcp.sock"), path)
}
