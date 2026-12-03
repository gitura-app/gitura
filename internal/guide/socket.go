package guide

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

	"gitura/internal/logger"
)

const drainTimeout = 5 * time.Second

// SocketPath is where the running app listens for `gitura mcp` bridges.
func SocketPath() (string, error) {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" && runtime.GOOS == "linux" {
		return filepath.Join(dir, "gitura", "mcp.sock"), nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gitura", "mcp.sock"), nil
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
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = c.Close()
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
// nothing is listening, and returns when either side closes.
func Bridge(path string, stdin io.Reader, stdout io.Writer, launch func() error, wait time.Duration) error {
	conn, err := net.Dial("unix", path)
	if err != nil {
		if err := launch(); err != nil {
			return fmt.Errorf("start gitura: %w", err)
		}
		conn, err = dialUntil(path, wait)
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

func dialUntil(path string, wait time.Duration) (net.Conn, error) {
	deadline := time.Now().Add(wait)
	for {
		conn, err := net.Dial("unix", path)
		if err == nil || time.Now().After(deadline) {
			return conn, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// LaunchApp starts this executable as the app, detached from the calling bridge and its stdio.
func LaunchApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe) // #nosec G204 -- this binary itself, no arguments.
	cmd.SysProcAttr = detached()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
