package inbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

type cliOut struct {
	code           int
	stdout, stderr string
}

func runCLI(t *testing.T, s *Store, stdin string, args ...string) cliOut {
	var stdout, stderr bytes.Buffer
	code := RunCLI(testCtx(t), Local(s), args, strings.NewReader(stdin), &stdout, &stderr)
	return cliOut{code, stdout.String(), stderr.String()}
}

func TestRunCLI_PostJSON_PrintsIDAndStores(t *testing.T) {
	s := newTestStore(t)
	out := runCLI(t, s, `{"key":"nightly:1","source":"Nightly","title":"Approve deploy","actions":[{"id":"go","label":"Go"}]}`, "post")
	require.Equal(t, 0, out.code, out.stderr)
	id := strings.TrimSpace(out.stdout)
	it, err := s.Get(testCtx(t), id)
	require.NoError(t, err)
	assert.Equal(t, "Approve deploy", it.Title)
	assert.Equal(t, "nightly:1", it.Key)
}

func TestRunCLI_PostBadInput_ExitsOne(t *testing.T) {
	for name, stdin := range map[string]string{
		"unknown field": `{"source":"S","title":"T","bogus":1}`,
		"not json":      `nope`,
		"invalid item":  `{"source":"S"}`,
		"bad session":   `{"source":"S","title":"T","session":{"app":"t3","id":"1","name":"x"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			out := runCLI(t, newTestStore(t), stdin, "post")
			assert.Equal(t, 1, out.code)
			assert.Contains(t, out.stderr, "validation:")
			assert.Empty(t, out.stdout)
		})
	}
}

func TestRunCLI_PostTooLarge_ExitsOne(t *testing.T) {
	out := runCLI(t, newTestStore(t), `{"source":"S","title":"T","body_md":"`+strings.Repeat("x", MaxPostBytes)+`"}`, "post")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "larger than")
}

func TestRunCLI_PostWithArgs_ExitsTwo(t *testing.T) {
	out := runCLI(t, newTestStore(t), `{"source":"S","title":"T"}`, "post", "extra")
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
			out := runCLI(t, s, "", args...)
			require.Equal(t, 0, out.code, out.stderr)
			assert.Equal(t, it.ID+"\n", out.stdout)
			got, err := s.Get(testCtx(t), it.ID)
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
		out := runCLI(t, s, "", args...)
		assert.Equal(t, 2, out.code, args)
	}
}

func TestRunCLI_CloseUnknownRef_ExitsOne(t *testing.T) {
	out := runCLI(t, newTestStore(t), "", "close", "nope")
	assert.Equal(t, 1, out.code)
	assert.Contains(t, out.stderr, "notfound:")
}

func TestRunCLI_List_PrintsTableOrJSON(t *testing.T) {
	s := newTestStore(t)
	a := mustPost(t, s, post("a", "Alpha title"))
	b := mustPost(t, s, post("b", "Beta title"))
	require.NoError(t, s.Dismiss(testCtx(t), b.ID))

	table := runCLI(t, s, "", "list")
	require.Equal(t, 0, table.code, table.stderr)
	lines := strings.Split(strings.TrimSpace(table.stdout), "\n")
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"ID", "STATUS", "SOURCE", "TITLE"}, strings.Fields(lines[0]))
	assert.Contains(t, lines[1], b.ID)
	assert.Contains(t, lines[2], "Alpha title")

	js := runCLI(t, s, "", "list", "--json", "--status", "open")
	require.Equal(t, 0, js.code, js.stderr)
	var items []model.InboxItem
	require.NoError(t, json.Unmarshal([]byte(js.stdout), &items))
	require.Len(t, items, 1)
	assert.Equal(t, a.ID, items[0].ID)

	empty := runCLI(t, s, "", "list", "--json", "--source", "Nobody")
	require.Equal(t, 0, empty.code, empty.stderr)
	assert.Equal(t, "[]\n", empty.stdout)
}

func TestRunCLI_ListRepo_PrintsOnlyThatRepo(t *testing.T) {
	s := newTestStore(t)
	mustPost(t, s, post("a", "Elsewhere"))
	posted := runCLI(t, s, `{"source":"S","title":"T","repo":"Acme/API","session":{"app":"pi","id":"s1","url":"https://pi.example/s1"}}`, "post")
	require.Equal(t, 0, posted.code, posted.stderr)

	out := runCLI(t, s, "", "list", "--json", "--repo", "acme/api")
	require.Equal(t, 0, out.code, out.stderr)
	var items []model.InboxItem
	require.NoError(t, json.Unmarshal([]byte(out.stdout), &items))
	require.Len(t, items, 1)
	assert.Equal(t, "Acme/API", items[0].Repo)
	assert.Equal(t, &model.InboxSession{App: "pi", ID: "s1", URL: "https://pi.example/s1"}, items[0].Session)
}

func TestRunCLI_ListBadInput_ExitsWithError(t *testing.T) {
	s := newTestStore(t)
	assert.Equal(t, 1, runCLI(t, s, "", "list", "--status", "bogus").code)
	assert.Equal(t, 1, runCLI(t, s, "", "list", "--repo", "api").code)
	assert.Equal(t, 2, runCLI(t, s, "", "list", "extra").code)
	assert.Equal(t, 2, runCLI(t, s, "", "list", "--bogus").code)
}

func TestRunCLI_UsageAndHelp_ExitCodes(t *testing.T) {
	s := newTestStore(t)
	unknown := runCLI(t, s, "", "frobnicate")
	assert.Equal(t, 2, unknown.code)
	assert.Contains(t, unknown.stderr, `unknown command "frobnicate"`)
	assert.Equal(t, 2, runCLI(t, s, "").code)
	for _, h := range []string{"help", "-h", "--help"} {
		out := runCLI(t, s, "", h)
		assert.Equal(t, 0, out.code, h)
		assert.Contains(t, out.stdout, "Usage: gitura inbox [--server URL | --local] post", h)
	}
}

func TestTarget_Precedence_FlagThenEnvThenLocal(t *testing.T) {
	for name, tc := range map[string]struct {
		args   []string
		env    string
		server string
		rest   []string
	}{
		"nothing":            {args: []string{"list"}, rest: []string{"list"}},
		"env":                {args: []string{"list"}, env: "https://env", server: "https://env", rest: []string{"list"}},
		"flag beats env":     {args: []string{"--server", "https://flag", "list", "--json"}, env: "https://env", server: "https://flag", rest: []string{"list", "--json"}},
		"local beats env":    {args: []string{"--local", "post"}, env: "https://env", rest: []string{"post"}},
		"help":               {args: []string{"--help"}, env: "https://env", server: "", rest: []string{"--help"}},
		"command flags stay": {args: []string{"close", "k", "--note", "x"}, env: "https://env", server: "https://env", rest: []string{"close", "k", "--note", "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			var stderr bytes.Buffer
			server, rest, code := Target(tc.args, func() (string, error) { return tc.env, nil }, &stderr)
			assert.Equal(t, -1, code, stderr.String())
			assert.Equal(t, tc.server, server)
			assert.Equal(t, tc.rest, rest)
		})
	}
}

func TestTarget_BadSelection_ExitsTwo(t *testing.T) {
	for _, args := range [][]string{{"--server", "https://a", "--local", "list"}, {"--bogus", "list"}, {"--server"}} {
		var stderr bytes.Buffer
		_, _, code := Target(args, func() (string, error) { return "", nil }, &stderr)
		assert.Equal(t, 2, code, args)
		assert.Contains(t, stderr.String(), "Usage:", args)
	}
}

func TestTarget_DefaultFails_OnlyWhenNeeded(t *testing.T) {
	broken := func() (string, error) { return "", errors.New("settings.toml: bad") }
	var stderr bytes.Buffer
	server, _, code := Target([]string{"--server", "https://flag", "list"}, broken, &stderr)
	assert.Equal(t, -1, code)
	assert.Equal(t, "https://flag", server)
	_, _, code = Target([]string{"--local", "list"}, broken, &stderr)
	assert.Equal(t, -1, code)
	_, _, code = Target([]string{"list"}, broken, &stderr)
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "settings.toml: bad")
}
