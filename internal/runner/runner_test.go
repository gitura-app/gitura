package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubstitutePlaceholders_UntrustedInput_StaysOneArgument(t *testing.T) {
	argv, err := parseArgv("mytool --flag {{instructions}}")
	if err != nil {
		t.Fatalf("parseArgv: %v", err)
	}

	cases := []struct {
		name  string
		input string
	}{
		{"apostrophe", "it's fine"},
		{"quote and flag", "x' --flag 'y"},
		{"quote and separator", "'; echo pwned; '"},
		{"command substitution", "$(id) `id`"},
		{"spaces", "please fix this line"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := substitutePlaceholders(argv, placeholderReplacer(tc.input, "", nil, true))
			want := []string{"mytool", "--flag", tc.input}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %#v, want %#v", got, want)
			}
		})
	}
}

func TestSubstitutePlaceholders_RepoPath_StaysOneArgument(t *testing.T) {
	argv, err := parseArgv("mytool --dir={{repo_path}}")
	if err != nil {
		t.Fatalf("parseArgv: %v", err)
	}

	got := substitutePlaceholders(argv, placeholderReplacer("", "/home/me/my repo", nil, false))
	want := []string{"mytool", "--dir=/home/me/my repo"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestSubstitutePlaceholders_Vars_ReplacedOnceWithinArgument(t *testing.T) {
	argv, err := parseArgv(`t3 thread start --title "PR #{{pr_number}}" . "{{comment_author}} on {{head_branch}}: {{instructions}}"`)
	if err != nil {
		t.Fatalf("parseArgv: %v", err)
	}
	vars := map[string]string{"pr_number": "42", "comment_author": "octocat", "head_branch": "feat/x"}

	got := substitutePlaceholders(argv, placeholderReplacer("rename {{pr_number}}", "", vars, true))
	want := []string{"t3", "thread", "start", "--title", "PR #42", ".", "octocat on feat/x: rename {{pr_number}}"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestRunArgv_Input_ReachesStdinAndStreams(t *testing.T) {
	var mu sync.Mutex
	var chunks strings.Builder
	r := RunArgv(context.Background(), "echo", []string{"cat"}, "", "hello\nworld", func(stream, chunk string) {
		mu.Lock()
		defer mu.Unlock()
		if stream == "stdout" {
			chunks.WriteString(chunk)
		}
	})
	require.Equal(t, 0, r.ExitCode, r.Stderr)
	assert.Equal(t, "hello\nworld", r.Stdout)
	assert.Equal(t, "hello\nworld", chunks.String())
	assert.Equal(t, "echo", r.CommandName)
	assert.Equal(t, "hello\nworld", r.Input)
	assert.NotEmpty(t, r.FinishedAt)
}

func TestRunArgv_NonZeroExit_CapturesCodeAndStderr(t *testing.T) {
	r := RunArgv(context.Background(), "fail", []string{"sh", "-c", "echo oops >&2; exit 3"}, "", "", nil)
	assert.Equal(t, 3, r.ExitCode)
	assert.Equal(t, "oops\n", r.Stderr)
	assert.False(t, r.Cancelled)
}

func TestRunArgv_Dir_IsWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	r := RunArgv(context.Background(), "pwd", []string{"pwd", "-P"}, dir, "", nil)
	require.Equal(t, 0, r.ExitCode, r.Stderr)
	want, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	assert.Equal(t, want, strings.TrimSpace(r.Stdout))
}

func TestRunArgv_EmptyArgv_FailsWithoutRunning(t *testing.T) {
	for _, argv := range [][]string{nil, {}, {""}} {
		r := RunArgv(context.Background(), "empty", argv, "", "x", nil)
		assert.Equal(t, -1, r.ExitCode, argv)
		assert.Contains(t, r.Stderr, "empty command", argv)
	}
}

func TestRunArgv_MissingProgram_FailsToStart(t *testing.T) {
	r := RunArgv(context.Background(), "missing", []string{filepath.Join(t.TempDir(), "nope")}, "", "", nil)
	assert.Equal(t, -1, r.ExitCode)
	assert.Contains(t, r.Stderr, "failed to start")
}

func TestRunArgv_CancelledWhileRunning_MarksCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	r := RunArgv(ctx, "sleep", []string{"sleep", "10"}, "", "", nil)
	assert.True(t, r.Cancelled)
	assert.Equal(t, -1, r.ExitCode)
}

func TestRunArgv_ShellMetacharactersInInput_PassedVerbatim(t *testing.T) {
	dir := t.TempDir()
	input := "$(touch PWNED); rm -rf x; `touch PWNED2` | tee PWNED3 && echo $HOME > PWNED4\n'\"\\"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "x"), []byte("keep"), 0o600))

	r := RunArgv(context.Background(), "cat", []string{"cat"}, dir, input, nil)
	require.Equal(t, 0, r.ExitCode, r.Stderr)
	assert.Equal(t, input, r.Stdout)
	for _, name := range []string{"PWNED", "PWNED2", "PWNED3", "PWNED4"} {
		assert.NoFileExists(t, filepath.Join(dir, name))
	}
	assert.FileExists(t, filepath.Join(dir, "x"))
}

func TestRunArgv_ShellMetacharactersInArgv_NotInterpreted(t *testing.T) {
	dir := t.TempDir()
	arg := "$(touch PWNED); `touch PWNED2`"
	r := RunArgv(context.Background(), "echo", []string{"echo", arg}, dir, "", nil)
	require.Equal(t, 0, r.ExitCode, r.Stderr)
	assert.Equal(t, arg+"\n", r.Stdout)
	assert.NoFileExists(t, filepath.Join(dir, "PWNED"))
	assert.NoFileExists(t, filepath.Join(dir, "PWNED2"))
}

func TestRunArgv_ExitRightAfterOutput_KeepsAllOutput(t *testing.T) {
	// Each run exits as soon as it writes, so output is lost if the pipes close before they are read.
	for w := range 8 {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			t.Parallel()
			for i := range 100 {
				r := RunArgv(context.Background(), "printf", []string{"sh", "-c", "printf out; printf err >&2"}, "", "", nil)
				require.Equal(t, "out", r.Stdout, "run %d", i)
				require.Equal(t, "err", r.Stderr, "run %d", i)
			}
		})
	}
}
