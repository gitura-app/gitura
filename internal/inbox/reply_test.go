package inbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitura/internal/model"
	"gitura/internal/runner"
)

// deliver does what the app does for a response with a reply command: run it with the message on stdin and
// record how it ended.
func deliver(t *testing.T, s *Store, r Response) model.RunResult {
	t.Helper()
	require.NotNil(t, r.Command)
	result := runner.RunArgv(context.Background(), "test", r.Command.Argv, r.Command.Cwd, r.Message, nil)
	require.NoError(t, s.RecordCommand(context.Background(), r.Item.ID, result))
	return result
}

func TestReplyCommand_WritesStdin_MessageArrivesAndItemActioned(t *testing.T) {
	s := newTestStore(t)
	dir := t.TempDir()
	p := post("k", "Reply to #1")
	p.ReplyCommand = &model.InboxReplyCommand{Argv: []string{"sh", "-c", `cat > "$1"`, "sh", "reply.txt"}, Cwd: dir}
	it := mustPost(t, s, p)

	text := "Use $(whoami); `id` | tee x && rm -rf ~"
	r, err := s.Respond(context.Background(), it.ID, "send", text)
	require.NoError(t, err)
	result := deliver(t, s, r)
	require.Equal(t, 0, result.ExitCode, result.Stderr)

	got, err := os.ReadFile(filepath.Join(dir, "reply.txt"))
	require.NoError(t, err)
	assert.Equal(t, r.Message, string(got))
	assert.Contains(t, string(got), text)
	assert.NoFileExists(t, filepath.Join(dir, "x"))

	final, err := s.Get(context.Background(), it.ID)
	require.NoError(t, err)
	assert.Equal(t, StatusActioned, final.Status)
	assert.Equal(t, KindCommand, last(final).Kind)
}

func TestReplyCommand_Fails_ItemStaysOpenWithError(t *testing.T) {
	s := newTestStore(t)
	p := post("k", "T")
	p.ReplyCommand = &model.InboxReplyCommand{Argv: []string{"sh", "-c", "cat >/dev/null; echo 'thread not found' >&2; exit 4"}}
	it := mustPost(t, s, p)
	r, err := s.Respond(context.Background(), it.ID, "send", "")
	require.NoError(t, err)
	result := deliver(t, s, r)
	assert.Equal(t, 4, result.ExitCode)

	final, err := s.Get(context.Background(), it.ID)
	require.NoError(t, err)
	assert.Equal(t, StatusOpen, final.Status)
	assert.Equal(t, 4, last(final).ExitCode)
	assert.Equal(t, "thread not found", last(final).Error)
}

func TestReplyCommand_MissingProgram_ItemStaysOpenWithError(t *testing.T) {
	s := newTestStore(t)
	p := post("k", "T")
	p.ReplyCommand = &model.InboxReplyCommand{Argv: []string{filepath.Join(t.TempDir(), "no-such-program")}}
	it := mustPost(t, s, p)
	r, err := s.Respond(context.Background(), it.ID, "send", "")
	require.NoError(t, err)
	deliver(t, s, r)

	final, err := s.Get(context.Background(), it.ID)
	require.NoError(t, err)
	assert.Equal(t, StatusOpen, final.Status)
	assert.NotEmpty(t, last(final).Error)
}
