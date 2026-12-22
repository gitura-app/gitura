package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestParseArgs_FlagsAndRef_ReturnsTarget(t *testing.T) {
	la, err := parseArgs([]string{"--new-window", "--repo", "o/r", "my-branch"}, "/w", io.Discard)
	require.NoError(t, err)
	assert.True(t, la.newWindow)
	assert.Equal(t, &launchTarget{dir: "/w", repo: "o/r", ref: "my-branch"}, la.target)
}

func TestParseArgs_Local_ReturnsLocalTarget(t *testing.T) {
	for _, tc := range []struct {
		args []string
		ref  string
	}{{[]string{"--local"}, ""}, {[]string{"--local", "../repo"}, "../repo"}} {
		la, err := parseArgs(tc.args, "/w", io.Discard)
		require.NoError(t, err)
		assert.Equal(t, &launchTarget{dir: "/w", ref: tc.ref, local: true}, la.target, tc.args)
	}
}

func TestParseArgs_LocalWithRepo_ReturnsError(t *testing.T) {
	_, err := parseArgs([]string{"--local", "--repo", "o/r"}, "/w", io.Discard)
	assert.Error(t, err)
}

func TestParseArgs_FocusWithoutTarget_ReturnsError(t *testing.T) {
	_, err := parseArgs([]string{"--focus"}, "/w", io.Discard)
	assert.Error(t, err)
}

func TestConfigureLaunch_Focus_SkipsSingleInstanceLockAndSetsFocus(t *testing.T) {
	for _, args := range [][]string{{"--focus", "12"}, {"--focus", "--local"}} {
		opts, a := &application.Options{}, New("")
		require.NoError(t, ConfigureLaunch(opts, a, args, ".", io.Discard))
		assert.Nil(t, opts.SingleInstance, args)
		assert.True(t, a.IsFocused(), args)
	}
}

func TestParseArgs_NoArgs_ReturnsNoTarget(t *testing.T) {
	la, err := parseArgs(nil, "/w", io.Discard)
	require.NoError(t, err)
	assert.Nil(t, la.target)
}

func TestConfigureLaunch_NewWindow_SkipsSingleInstanceLock(t *testing.T) {
	for _, tc := range []struct {
		args []string
		lock bool
	}{{[]string{"12"}, true}, {[]string{"--new-window", "12"}, false}} {
		opts, a := &application.Options{}, New("")
		require.NoError(t, ConfigureLaunch(opts, a, tc.args, ".", io.Discard))
		assert.Equal(t, tc.lock, opts.SingleInstance != nil, tc.args)
		assert.Equal(t, "12", a.launch.Load().ref)
	}
}

func TestSecondInstance_FullOSArgs_SkipsExecutable(t *testing.T) {
	a := New("")
	a.secondInstance(application.SecondInstanceData{
		Args:       []string{"/usr/bin/gitura", "--repo", "o/r", "12"},
		WorkingDir: "/w",
	})
	assert.Equal(t, &launchTarget{dir: "/w", repo: "o/r", ref: "12"}, a.launch.Load())
}

func TestConfigureLaunch_UnknownFlag_ReturnsError(t *testing.T) {
	assert.Error(t, ConfigureLaunch(&application.Options{}, New(""), []string{"--bogus"}, ".", io.Discard))
}

func TestActivationToken_LaunchEnv_SurvivesGTKUnsettingIt(t *testing.T) {
	if os.Getenv("GITURA_PRINT_ACTIVATION_TOKEN") != "" {
		fmt.Printf("token=%s\n", activationToken(launchEnv()))
		return
	}
	// A child process, because GTK only unsets the variables when its library loads.
	for _, tc := range []struct{ wayland, x11, want string }{
		{"wl", "x", "wl"}, {"", "x", "x"}, {"", "", ""},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestActivationToken_LaunchEnv_SurvivesGTKUnsettingIt$")
		cmd.Env = append(os.Environ(), "GITURA_PRINT_ACTIVATION_TOKEN=1",
			"XDG_ACTIVATION_TOKEN="+tc.wayland, "DESKTOP_STARTUP_ID="+tc.x11)
		out, err := cmd.Output()
		require.NoError(t, err, string(out))
		assert.Contains(t, string(out), "token="+tc.want+"\n", tc)
	}
}

func TestParseArgs_OpenStored_ReturnsStoredTarget(t *testing.T) {
	la, err := parseArgs([]string{"--open-guide", "g1"}, "/w", io.Discard)
	require.NoError(t, err)
	assert.Equal(t, &launchTarget{guideID: "g1"}, la.target)

	la, err = parseArgs([]string{"--focus", "--open-grill", "q1"}, "/w", io.Discard)
	require.NoError(t, err)
	assert.Equal(t, &launchTarget{grillID: "q1"}, la.target)
	assert.True(t, la.focus)
}

func TestParseArgs_OpenStoredCombined_ReturnsError(t *testing.T) {
	for _, args := range [][]string{
		{"--open-guide", "g1", "--open-grill", "q1"},
		{"--open-guide", "g1", "12"},
		{"--open-grill", "q1", "--repo", "o/r", "12"},
		{"--open-guide", "g1", "--local"},
		{"--open-grill", "q1", "--tour", "tour.json"},
		{"--open-guide", "g1", "--repo", "o/r"},
	} {
		_, err := parseArgs(args, "/w", io.Discard)
		assert.Error(t, err, args)
	}
}

func TestTakeLaunch_StoredTarget_ReturnsIDOnce(t *testing.T) {
	client, err := github.NewClient()
	require.NoError(t, err)
	for _, tc := range []struct {
		target launchTarget
		want   Launch
	}{
		{launchTarget{guideID: "g1"}, Launch{GuideID: "g1"}},
		{launchTarget{grillID: "q1"}, Launch{GrillID: "q1"}},
	} {
		a := New("")
		a.ctx = context.Background()
		signInAs(a, client, "")
		a.launch.Store(&tc.target)
		got, err := a.TakeLaunch()
		require.NoError(t, err)
		assert.Equal(t, &tc.want, got)
		again, err := a.TakeLaunch()
		require.NoError(t, err)
		assert.Nil(t, again)
	}
}

func TestSecondInstance_OpenGuide_QueuesStoredTarget(t *testing.T) {
	a := New("")
	a.secondInstance(application.SecondInstanceData{Args: []string{"/usr/bin/gitura", "--open-guide", "g1"}, WorkingDir: "/w"})
	assert.Equal(t, &launchTarget{guideID: "g1"}, a.launch.Load())
}
