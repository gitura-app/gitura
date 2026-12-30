package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/model"

	"app/internal/inbox"
	imodel "app/internal/model"
	"app/internal/remote"
	"app/models"
	"app/services"
)

type cliRun struct {
	code           int
	stdout, stderr string
}

func runInboxCLI(ctx context.Context, b inbox.Backend, stdin string, args ...string) cliRun {
	var stdout, stderr bytes.Buffer
	code := inbox.RunCLI(ctx, b, args, strings.NewReader(stdin), &stdout, &stderr)
	return cliRun{code, stdout.String(), stderr.String()}
}

// serverInbox signs user in to srv as `gitura mcp login` does, and returns the CLI's inbox there.
func serverInbox(t *testing.T, srvURL string, ctx context.Context, user *models.User) *remote.Inbox {
	t.Helper()
	keys := memKeyring{}
	require.NoError(t, remote.SignIn(context.Background(), srvURL+"/mcp", keys, consentAs(ctx, user), 0, nil))
	ib := remote.NewInbox(srvURL+"/mcp", keys)
	t.Cleanup(func() { _ = ib.Close() })
	return ib
}

var (
	itemIDs    = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	timestamps = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T[0-9:.]+Z`)
	seqs       = regexp.MustCompile(`"seq": \d+`)
)

// session runs the same commands as a script would, and returns their results with ids and times masked.
func session(ctx context.Context, b inbox.Backend) []cliRun {
	steps := []struct {
		stdin string
		args  []string
	}{
		{`{"key":"nightly:1","source":"Nightly","title":"Approve deploy","actions":[{"id":"go","label":"Go"}]}`, []string{"post"}},
		{`{"key":"nightly:2","source":"Nightly","title":"Second","body_md":"More"}`, []string{"post"}},
		{`{"key":"nightly:2","source":"Nightly","title":"Second, again"}`, []string{"post"}},
		{"", []string{"close", "nightly:2", "--note", "Deployed"}},
		{"", []string{"list"}},
		{"", []string{"list", "--json", "--status", "open"}},
		{"", []string{"list", "--json", "--source", "Nobody"}},
		{`{"source":"S"}`, []string{"post"}},
		{`{"source":"S","title":"T","bogus":1}`, []string{"post"}},
		{"", []string{"close", "nope"}},
		{"", []string{"list", "--status", "bogus"}},
		{"", []string{"list", "extra"}},
		{`{"source":"Triage","title":"Merge it?","repo":"Acme/API","session":{"app":"t3","id":"thr_1","url":"https://t3.example/thr_1"}}`, []string{"post"}},
		{"", []string{"list", "--json", "--repo", "acme/api"}},
		{"", []string{"list", "--repo", "api"}},
		{`{"body_md":"A revised plan","actions":[]}`, []string{"reply", "nightly:1"}},
		{`{"body_md":"x"}`, []string{"reply", "nope"}},
		{"", []string{"list", "--json", "--status", "open", "--source", "Nightly"}},
	}
	out := make([]cliRun, len(steps))
	for i, s := range steps {
		r := runInboxCLI(ctx, b, s.stdin, s.args...)
		for _, re := range []*regexp.Regexp{itemIDs, timestamps} {
			r.stdout = re.ReplaceAllString(r.stdout, "X")
		}
		r.stdout = seqs.ReplaceAllString(r.stdout, `"seq": 0`)
		out[i] = r
	}
	return out
}

func TestInboxCLI_Server_SameOutputAndExitCodesAsLocal(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv, ctx := serveOverHTTP(t)
	alice, bob := int64(7), int64(8)
	onServer := models.User{GitHubID: &alice, Login: "alice"}
	local := models.User{GitHubID: &bob, Login: "bob"}
	require.NoError(t, model.Create(ctx, &onServer))
	require.NoError(t, model.Create(ctx, &local))

	want := session(ctx, inbox.Local(inbox.NewStore(local.ID)))
	got := session(context.Background(), serverInbox(t, srv.URL, ctx, &onServer))

	assert.Equal(t, want, got)
	assert.Equal(t, 0, want[0].code)
	assert.Equal(t, 1, want[7].code)
	assert.Equal(t, 2, want[11].code)
	assert.Contains(t, want[13].stdout, `"repo": "Acme/API"`)
	assert.Contains(t, want[13].stdout, `"id": "thr_1"`)
	assert.Equal(t, 1, want[14].code)
	assert.Equal(t, 0, want[15].code, want[15].stderr)
	assert.Equal(t, 1, want[16].code)
	assert.Contains(t, want[17].stdout, `"summary": "A revised plan"`)
	assert.Contains(t, want[17].stdout, `"actions": []`)
	n, err := model.Query[models.InboxItem]().WhereEq("user_id", onServer.ID).Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 3, n, "the server build's commands reached the server")
}

func TestInboxCLI_ServerReplyCommand_RunByThisHostsBridge(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	srv, ctx := serveOverHTTP(t)
	id := int64(7)
	alice := models.User{GitHubID: &id, Login: "alice"}
	require.NoError(t, model.Create(ctx, &alice))
	keys := memKeyring{}
	connectBridgeWith(t, srv, ctx, &alice, keys)

	// The script posts from its own process, signed in through the bridge's sign-in.
	out := filepath.Join(t.TempDir(), "reply.txt")
	cli := remote.NewInbox(srv.URL+"/mcp", keys)
	t.Cleanup(func() { _ = cli.Close() })
	posted := runInboxCLI(context.Background(), cli, `{"source":"Cron","title":"Ship it?","actions":[{"id":"go","label":"Go"}],
		"reply_command":{"argv":["sh","-c","cat > \"$0\"; echo ran here","`+out+`"]}}`, "post")
	require.Equal(t, 0, posted.code, posted.stderr)
	itemID := strings.TrimSpace(posted.stdout)

	kept, err := filepath.Glob(filepath.Join(state, "gitura", "bridge", "*", "items", itemID+".json"))
	require.NoError(t, err)
	require.Len(t, kept, 1, "the argv is kept in the bridge's state")
	var cmd imodel.InboxReplyCommand
	b, err := os.ReadFile(kept[0])
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, &cmd))
	assert.Equal(t, "sh", cmd.Argv[0])

	row, err := model.Query[models.InboxItem]().WhereEq("id", itemID).First(ctx)
	require.NoError(t, err)
	assert.Nil(t, row.ReplyCommand, "the argv never reaches the server")
	assert.Contains(t, row.ReplyHost, "gitura mcp on ", "queued for the bridge's client")

	a := services.From(ctx).Workspaces.For(&alice)
	_, err = a.RespondInboxItem(itemID, "go", "")
	require.NoError(t, err)
	var it imodel.InboxItem
	require.Eventually(t, func() bool {
		it, err = a.GetInboxItem(itemID)
		return err == nil && it.Status == inbox.StatusActioned
	}, 20*time.Second, 50*time.Millisecond)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(got), "Action: Go (go)")
	assert.Equal(t, "ran here", it.Events[len(it.Events)-1].Output)
}
