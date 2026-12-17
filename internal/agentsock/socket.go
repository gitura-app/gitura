// Package agentsock connects `gitura mcp` bridges to the running app over a Unix socket.
package agentsock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/fsutil"
	"app/internal/logger"
)

const drainTimeout = 5 * time.Second

// SocketPath is where the running app listens for `gitura mcp` bridges.
func SocketPath() (string, error) {
	if runtime.GOOS == "linux" {
		dir := os.Getenv("XDG_RUNTIME_DIR")
		if dir == "" {
			// Hosts that strip the environment (MCP gateways, services) must still meet the app here.
			if d := fmt.Sprintf("/run/user/%d", os.Getuid()); fsutil.IsDir(d) {
				dir = d
			}
		}
		if dir != "" {
			return filepath.Join(dir, "gitura", "mcp.sock"), nil
		}
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gitura", "mcp.sock"), nil
}

// Listening reports whether an app answers on the socket at path.
func Listening(path string) bool {
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// Listen opens the socket at path in a directory only this user can enter; that directory's mode
// is the only access control. It fails when another instance is already listening there.
func Listen(path string) (net.Listener, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// #nosec G302 -- a directory needs its search bit; 0700 is owner-only.
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	if Listening(path) {
		return nil, fmt.Errorf("guide: another gitura is serving %s", path)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return net.Listen("unix", path)
}

// Serve runs server as one MCP session per connection on ln until ctx ends.
func Serve(ctx context.Context, ln net.Listener, server *mcp.Server) {
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() == nil {
				logger.L.Warn("guide: accept failed", "err", err)
			}
			return
		}
		session, err := server.Connect(ctx, &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
		if err != nil {
			logger.L.Warn("guide: MCP session failed to start", "err", err)
			_ = conn.Close()
			continue
		}
		go func() { _ = session.Wait() }()
	}
}

// Bridge connects stdin and stdout to the app's socket at path, starting the app with launch when
// nothing is listening, and returns when either side closes. launch reports on its channel when the
// app exits, so a launch that dies before listening fails at once instead of after wait.
func Bridge(path string, stdin io.Reader, stdout io.Writer, launch func() (<-chan error, error), wait time.Duration) error {
	conn, err := net.Dial("unix", path)
	if err != nil {
		exited, err := launch()
		if err != nil {
			return fmt.Errorf("start gitura: %w", err)
		}
		conn, err = dialUntil(path, wait, exited)
		if err != nil {
			return fmt.Errorf("gitura did not start listening on %s: %w", path, err)
		}
	}
	defer func() { _ = conn.Close() }()
	in, out := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := io.Copy(conn, stdin)
		if uc, ok := conn.(*net.UnixConn); ok {
			_ = uc.CloseWrite()
		}
		in <- err
	}()
	go func() {
		_, err := io.Copy(stdout, conn)
		out <- err
	}()
	select {
	case err := <-out:
		return err
	case err := <-in:
		if err != nil {
			return err
		}
		// stdin ended cleanly: deliver pending replies, but don't outlive an open wait_for_events (up to 300s).
		select {
		case err := <-out:
			return err
		case <-time.After(drainTimeout):
			return nil
		}
	}
}

func dialUntil(path string, wait time.Duration, exited <-chan error) (net.Conn, error) {
	deadline := time.Now().Add(wait)
	for {
		conn, err := net.Dial("unix", path)
		if err == nil || time.Now().After(deadline) {
			return conn, err
		}
		select {
		case exitErr := <-exited:
			if conn, err := net.Dial("unix", path); err == nil {
				return conn, nil
			}
			if exitErr == nil {
				// A clean exit usually means it handed off to a running app that listens elsewhere.
				return nil, errors.New("the app exited without listening; is a running gitura using another XDG_RUNTIME_DIR?")
			}
			return nil, fmt.Errorf("the app exited: %w", exitErr)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// LaunchApp starts this executable as the app, detached from the calling bridge and its stdio, and
// returns a channel that receives its exit.
func LaunchApp() (<-chan error, error) {
	return StartApp()
}

// StartApp starts this executable as the app with args, detached from the caller and its stdio, and returns
// a channel that receives its exit. A running app takes the args over and the started one exits.
func StartApp(args ...string) (<-chan error, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, args...) // #nosec G204 -- this binary itself, with launch flags its callers build.
	cmd.SysProcAttr = detached()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return exited, nil
}
