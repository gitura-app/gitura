package keyring

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// File is a Store that keeps each entry in its own 0600 file in Dir, for hosts without a Secret Service.
type File struct {
	Dir string
}

// StateDir returns ${XDG_STATE_HOME:-$HOME/.local/state}/gitura.
func StateDir() (string, error) {
	if d := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "gitura"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("keyring: find the state directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "gitura"), nil
}

func (f File) path(acct string) string {
	return filepath.Join(f.Dir, url.QueryEscape(acct)+".json")
}

// Set writes pwd to acct's file atomically, so a crash never leaves half a sign-in.
func (f File) Set(_, acct, pwd string) error {
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(f.Dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.Dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(pwd); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.path(acct))
}

// Get reads acct's file; a missing one is keyring.ErrNotFound, as in the keyring.
func (f File) Get(_, acct string) (string, error) {
	b, err := os.ReadFile(f.path(acct))
	if errors.Is(err, fs.ErrNotExist) {
		return "", keyring.ErrNotFound
	}
	return string(b), err
}

// Delete removes acct's file; a missing one is keyring.ErrNotFound, as in the keyring.
func (f File) Delete(_, acct string) error {
	err := os.Remove(f.path(acct))
	if errors.Is(err, fs.ErrNotExist) {
		return keyring.ErrNotFound
	}
	return err
}

var (
	errNoSessionBus    = errors.New("no D-Bus session bus")
	errNoSecretService = errors.New("no Secret Service (org.freedesktop.secrets) on the session bus")
)

// probeSecretService returns errNoSessionBus or errNoSecretService when the Secret Service can't be reached.
// It never launches a bus, unlike go-keyring, which would start a stray dbus-daemon on a headless host.
var probeSecretService = func() error {
	conn, err := dbus.SessionBusPrivateNoAutoStartup()
	if err != nil {
		return fmt.Errorf("%w: %w", errNoSessionBus, err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.Auth(nil); err != nil {
		return fmt.Errorf("%w: %w", errNoSessionBus, err)
	}
	if err := conn.Hello(); err != nil {
		return fmt.Errorf("%w: %w", errNoSessionBus, err)
	}
	const name = "org.freedesktop.secrets"
	var owned bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned); err != nil || owned {
		return err
	}
	var activatable []string
	if err := conn.BusObject().Call("org.freedesktop.DBus.ListActivatableNames", 0).Store(&activatable); err != nil {
		return err
	}
	if !slices.Contains(activatable, name) {
		return errNoSecretService
	}
	return nil
}

// SignInStore returns where `gitura mcp --server` keeps its sign-in to endpoint: a File in StateDir when
// forceFile is set, a file for endpoint is already there, or no Secret Service is reachable; otherwise the
// system keyring. An existing file wins so every bridge on the host finds the sign-in `--sign-in-file` made. A
// keyring that is there but locked or refuses its prompt stays the store, so its error surfaces instead of
// sign-ins splitting between the two.
func SignInStore(endpoint string, forceFile bool) (Store, error) {
	dir, err := StateDir()
	if err != nil {
		return nil, err
	}
	file := File{Dir: dir}
	reason := fileStoreReason(file, endpoint, forceFile)
	if reason == "" {
		return System, nil
	}
	fmt.Fprintf(os.Stderr, "gitura: keeping the sign-in in %s (%s)\n", dir, reason)
	return file, nil
}

// fileStoreReason says why the sign-in to endpoint belongs in file, or "" when it belongs in the keyring.
func fileStoreReason(file File, endpoint string, forceFile bool) string {
	if forceFile {
		return "--sign-in-file"
	}
	if _, err := os.Stat(file.path(serverSignInPrefix + endpoint)); err == nil {
		return "signed in there before"
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return ""
	}
	if err := probeSecretService(); errors.Is(err, errNoSessionBus) || errors.Is(err, errNoSecretService) {
		return err.Error()
	}
	return ""
}
