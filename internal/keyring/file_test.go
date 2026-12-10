package keyring

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestSignInStore_ProbeOutcome_PicksStore(t *testing.T) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		t.Skip("the keyring is always reachable here")
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cases := []struct {
		name     string
		probe    error
		wantFile bool
	}{
		{"secret service there", nil, false},
		{"no session bus", fmt.Errorf("%w: dbus: couldn't determine address of session bus", errNoSessionBus), true},
		{"name not provided", errNoSecretService, true},
		{"bus call refused", dbus.Error{Name: "org.freedesktop.DBus.Error.AccessDenied"}, false},
		{"other failure", errors.New("dbus: connection closed"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stubProbe(t, func() error { return c.probe })
			got, err := SignInStore("https://g.example/mcp", false)
			require.NoError(t, err)
			_, isFile := got.(File)
			assert.Equal(t, c.wantFile, isFile)
		})
	}
}

func stubProbe(t *testing.T, probe func() error) {
	orig := probeSecretService
	probeSecretService = probe
	t.Cleanup(func() { probeSecretService = orig })
}

func TestSignInStore_FileSavedBefore_UsesFileWithKeyringThere(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	stubProbe(t, func() error { return nil })
	file := File{Dir: filepath.Join(dir, "gitura")}
	require.NoError(t, SaveServerSignIn(file, "https://g.example/mcp", `{"client_id":"c1"}`))

	got, err := SignInStore("https://g.example/mcp", false)
	require.NoError(t, err)
	assert.Equal(t, file, got)

	got, err = SignInStore("https://other.example/mcp", false)
	require.NoError(t, err)
	assert.Equal(t, System, got, "another server's sign-in stays in the keyring")
}

func TestSignInStore_Forced_UsesFileWithoutProbing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	stubProbe(t, func() error { panic("probed") })
	got, err := SignInStore("https://g.example/mcp", true)
	require.NoError(t, err)
	assert.Equal(t, File{Dir: filepath.Join(dir, "gitura")}, got)
}

// A keyring that is there but locked keeps its error: falling back would split sign-ins between two stores.
func TestServerSignIn_LockedKeyring_ReturnsError(t *testing.T) {
	_, err := ServerSignIn(lockedKeys{}, "https://g.example/mcp")
	require.ErrorContains(t, err, "failed to unlock")
}

type lockedKeys struct{}

func (lockedKeys) Set(_, _, _ string) error { return errors.New("failed to unlock correct collection") }
func (lockedKeys) Get(_, _ string) (string, error) {
	return "", errors.New("failed to unlock correct collection")
}
func (lockedKeys) Delete(_, _ string) error { return errors.New("failed to unlock correct collection") }

func TestStateDir_RelativeXDG_FallsBackToHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "relative")
	t.Setenv("HOME", "/home/u")
	dir, err := StateDir()
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, "/home/u/.local/state/gitura", dir)
	}
}

func TestFile_SaveReadDelete_PrivateFilesPerEndpoint(t *testing.T) {
	f := File{Dir: filepath.Join(t.TempDir(), "gitura")}
	require.NoError(t, SaveServerSignIn(f, "https://a.example/mcp", `{"a":1}`))
	require.NoError(t, SaveServerSignIn(f, "https://b.example/mcp", `{"b":1}`))
	require.NoError(t, SaveServerSignIn(f, "https://a.example/mcp", `{"a":2}`))

	v, err := ServerSignIn(f, "https://a.example/mcp")
	require.NoError(t, err)
	assert.Equal(t, `{"a":2}`, v)
	entries, err := os.ReadDir(f.Dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2, "one file per endpoint and no temp files left")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(f.Dir)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
		for _, e := range entries {
			info, err := e.Info()
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), e.Name())
		}
	}

	require.NoError(t, SaveServerSignIn(f, "https://a.example/mcp", ""))
	v, err = ServerSignIn(f, "https://a.example/mcp")
	require.NoError(t, err)
	assert.Empty(t, v)
	require.NoError(t, SaveServerSignIn(f, "https://a.example/mcp", ""), "deleting a missing sign-in")
}

func TestFile_LooseDir_TightensTo0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix modes")
	}
	f := File{Dir: t.TempDir()}
	require.NoError(t, os.Chmod(f.Dir, 0o755))
	require.NoError(t, f.Set(service, "x", "v"))
	info, err := os.Stat(f.Dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestFile_RenameFails_LeavesNoTempFile(t *testing.T) {
	f := File{Dir: t.TempDir()}
	// A non-empty directory in the entry's place makes the final rename fail.
	require.NoError(t, os.MkdirAll(filepath.Join(f.path("x"), "busy"), 0o700))
	require.Error(t, f.Set(service, "x", "v"))
	entries, err := os.ReadDir(f.Dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestFile_Missing_ReturnsErrNotFound(t *testing.T) {
	f := File{Dir: t.TempDir()}
	_, err := f.Get(service, "missing")
	require.ErrorIs(t, err, keyring.ErrNotFound)
	require.ErrorIs(t, f.Delete(service, "missing"), keyring.ErrNotFound)
}
