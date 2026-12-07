package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitura/internal/model"
)

type cliOut struct {
	code           int
	stdout, stderr string
}

func runCLI(s *Store, stdin string, args ...string) cliOut {
	var stdout, stderr bytes.Buffer
	code := RunCLI(context.Background(), s, args, strings.NewReader(stdin), &stdout, &stderr)
	return cliOut{code, stdout.String(), stderr.String()}
}

func TestRunCLI_PostJSON_PrintsIDAndStores(t *testing.T) {
	s := newTestStore(t)
	out := runCLI(s, `{"key":"nightly:1","source":"Nightly","title":"Approve deploy","actions":[{"id":"go","label":"Go"}]}`, "post")
	require.Equal(t, 0, out.code, out.stderr)
	id := strings.TrimSpace(out.stdout)
	it, err := s.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, "Approve deploy", it.Title)
	assert.Equal(t, "nightly:1", it.Key)
}

func TestRunCLI_PostBadInput_ExitsOne(t *testing.T) {
	for name, stdin := range map[string]string{
		"unknown field": `{"source":"S","title":"T","bogus":1}`,
		"not json":      `nope`,
		"invalid item":  `{"source":"S"}`,
	} {
		t.Run(name, func(t *testing.T) {
			out := runCLI(newTestStore(t), stdin, "post")
			assert.Equal(t, 1, out.code)
			assert.Contains(t, out.stderr, "validation:")
			assert.Empty(t, out.stdout)
		})
	}
}

func TestRunCLI_PostTooLarge_ExitsOne(t *testing.T) {
	out := runCLI(newTestStore(t), `{"source":"S","title":"T","body_md":"`+strings.Repeat("x", MaxPostBytes)+`"}`, "post")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "larger than")
}

func TestRunCLI_PostWithArgs_ExitsTwo(t *testing.T) {
	out := runCLI(newTestStore(t), `{"source":"S","title":"T"}`, "post", "extra")
	assert.Equal(t, 2, out.code)
	assert.Contains(t, out.stderr, "Usage:")
}

func TestRunCLI_CloseNoteBeforeOrAfterRef_LogsNote(t *testing.T) {
	for name, args := range map[string][]string{
		"note first": {"close", "--note", "Deployed", "k"},
		"note last":  {"close", "k", "--note", "Deployed"},
		"note equal": {"close", "k", "--note=Deployed"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestStore(t)
			it := mustPost(t, s, post("k", "T"))
			out := runCLI(s, "", args...)
			require.Equal(t, 0, out.code, out.stderr)
			assert.Equal(t, it.ID+"\n", out.stdout)
			got, err := s.Get(context.Background(), it.ID)
			require.NoError(t, err)
			assert.Equal(t, StatusDone, got.Status)
			assert.Equal(t, KindClosed, last(got).Kind)
			assert.Equal(t, "Deployed", last(got).Text)
		})
	}
}

func TestRunCLI_CloseBadRefs_ExitsTwo(t *testing.T) {
	s := newTestStore(t)
	for _, args := range [][]string{{"close"}, {"close", "--note", "x"}, {"close", "a", "b"}, {"close", "a", "--bogus"}} {
		out := runCLI(s, "", args...)
		assert.Equal(t, 2, out.code, args)
	}
}

func TestRunCLI_CloseUnknownRef_ExitsOne(t *testing.T) {
	out := runCLI(newTestStore(t), "", "close", "nope")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "notfound:")
}

func TestRunCLI_List_PrintsTableOrJSON(t *testing.T) {
	s := newTestStore(t)
	a := mustPost(t, s, post("a", "Alpha title"))
	b := mustPost(t, s, post("b", "Beta title"))
	require.NoError(t, s.Dismiss(context.Background(), b.ID))

	table := runCLI(s, "", "list")
	require.Equal(t, 0, table.code, table.stderr)
	lines := strings.Split(strings.TrimSpace(table.stdout), "\n")
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"ID", "STATUS", "SOURCE", "TITLE"}, strings.Fields(lines[0]))
	assert.Contains(t, lines[1], b.ID)
	assert.Contains(t, lines[2], "Alpha title")

	js := runCLI(s, "", "list", "--json", "--status", "open")
	require.Equal(t, 0, js.code, js.stderr)
	var items []model.InboxItem
	require.NoError(t, json.Unmarshal([]byte(js.stdout), &items))
	require.Len(t, items, 1)
	assert.Equal(t, a.ID, items[0].ID)

	empty := runCLI(s, "", "list", "--json", "--source", "Nobody")
	require.Equal(t, 0, empty.code, empty.stderr)
	assert.Equal(t, "[]\n", empty.stdout)
}

func TestRunCLI_ListBadInput_ExitsWithError(t *testing.T) {
	s := newTestStore(t)
	assert.Equal(t, 1, runCLI(s, "", "list", "--status", "bogus").code)
	assert.Equal(t, 2, runCLI(s, "", "list", "extra").code)
	assert.Equal(t, 2, runCLI(s, "", "list", "--bogus").code)
}

func TestRunCLI_UsageAndHelp_ExitCodes(t *testing.T) {
	s := newTestStore(t)
	unknown := runCLI(s, "", "frobnicate")
	assert.Equal(t, 2, unknown.code)
	assert.Contains(t, unknown.stderr, `unknown command "frobnicate"`)
	assert.Equal(t, 2, runCLI(s, "").code)
	for _, h := range []string{"help", "-h", "--help"} {
		out := runCLI(s, "", h)
		assert.Equal(t, 0, out.code, h)
		assert.Contains(t, out.stdout, "Usage: gitura inbox post", h)
	}
}
