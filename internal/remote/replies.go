package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/inbox"
	"app/internal/model"
	"app/internal/runner"
)

const (
	// replyWait is how long one GET for replies waits on the server, which caps it under its proxy's timeout.
	replyWait = 50
	// replyRetry is how long the bridge waits after a failed GET, or to take over polling from another bridge.
	replyRetry = 15 * time.Second
	// runTimeout stops a reply command that hangs; the server tab has no Stop button.
	runTimeout = 10 * time.Minute
	// maxReport caps each of stdout and stderr sent back; the server keeps less.
	maxReport = 16 << 10
	// sweepEvery is how often the polling bridge deletes the commands of items that are done.
	sweepEvery = 24 * time.Hour
)

// errNoReplies is a server that predates bridge replies.
var errNoReplies = errors.New("the server has no bridge replies")

// itemID guards the file names the server's item IDs become.
var itemID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// replies keeps the reply commands of the inbox items this machine's bridges posted to one server, under
// $XDG_STATE_HOME/gitura, and runs them when the server hands over a response. Every bridge on the machine
// shares that directory and its sign-in, so they post into it alike; one at a time, the holder of its lock,
// collects responses and runs them, which keeps a response from running twice.
type replies struct {
	dir      string
	endpoint string
	token    func(context.Context) (string, error)
	http     *http.Client
	// live returns the IDs of the user's items that are not done.
	live func(context.Context) (map[string]bool, error)

	mu      sync.Mutex
	running map[int64]bool
	runs    sync.WaitGroup
}

// reply is a response the server hands over.
type reply struct {
	ID      int64  `json:"id"`
	ItemID  string `json:"item_id"`
	Message string `json:"message"`
}

// journal is a reply's run, written before it starts and again with its result: a reply that comes back
// with a result is reported again rather than run again, and one without was cut short by a bridge that died.
type journal struct {
	Result *model.RunResult `json:"result,omitempty"`
}

func newReplies(endpoint string, token func(context.Context) (string, error), live func(context.Context) (map[string]bool, error), client *http.Client) (*replies, error) {
	state, err := stateDir()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(endpoint))
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	u.Path += "/replies"
	return &replies{
		dir: filepath.Join(state, "bridge", hex.EncodeToString(sum[:8])), endpoint: u.String(),
		token: token, live: live, http: client, running: map[int64]bool{},
	}, nil
}

// stateDir is $XDG_STATE_HOME/gitura, by default ~/.local/state/gitura.
func stateDir() (string, error) {
	if d := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "gitura"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("bridge state: %w", err)
	}
	return filepath.Join(home, ".local", "state", "gitura"), nil
}

// StripReply returns post_inbox_item's arguments with their reply_command taken out, and bridge_reply set in
// its place so the server queues the item's responses for this bridge, and the command, nil when there is none.
func StripReply(args json.RawMessage) (json.RawMessage, *model.InboxReplyCommand, error) {
	var fields map[string]json.RawMessage
	if len(args) == 0 || json.Unmarshal(args, &fields) != nil {
		return args, nil, nil
	}
	raw, set := fields["reply_command"]
	if !set || string(raw) == "null" {
		return args, nil, nil
	}
	var cmd model.InboxReplyCommand
	if err := json.Unmarshal(raw, &cmd); err != nil {
		return nil, nil, fmt.Errorf("validation: reply_command: %w", err)
	}
	if err := inbox.CheckReplyCommand(&cmd); err != nil {
		return nil, nil, err
	}
	delete(fields, "reply_command")
	fields[inbox.BridgeReplyArg] = json.RawMessage("true")
	out, err := json.Marshal(fields)
	return out, &cmd, err
}

// keep saves cmd as the reply command of the item res posted, or forgets the item's command when cmd is nil
// (a re-post without one).
func (r *replies) keep(res *mcp.CallToolResult, cmd *model.InboxReplyCommand) error {
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return err
	}
	var posted struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(b, &posted); err != nil || !itemID.MatchString(posted.ID) {
		if cmd == nil {
			return nil
		}
		return fmt.Errorf("the server answered no usable item id (%s)", b)
	}
	path := filepath.Join(r.dir, "items", posted.ID+".json")
	if cmd == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeFile(path, cmd)
}

// command is the reply command kept for item.
func (r *replies) command(item string) (model.InboxReplyCommand, error) {
	var cmd model.InboxReplyCommand
	if !itemID.MatchString(item) {
		return cmd, fmt.Errorf("the server named item %q", item)
	}
	err := readFile(filepath.Join(r.dir, "items", item+".json"), &cmd)
	if errors.Is(err, os.ErrNotExist) {
		return cmd, fmt.Errorf("this machine keeps no reply command for item %s; its bridge state in %s is gone", item, r.dir)
	}
	return cmd, err
}

// writeFile writes v as JSON to path through a rename, so a reader never sees half of it; only this user
// can read it.
func writeFile(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readFile(path string, v any) error {
	// #nosec G304 -- a path under the bridge's own state directory, from a validated item or reply id.
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// poll collects and runs this machine's responses until ctx ends, whenever this bridge holds the lock.
func (r *replies) poll(ctx context.Context) {
	for {
		if err := os.MkdirAll(r.dir, 0o700); err == nil {
			unlock, held, err := tryLock(filepath.Join(r.dir, "poll.lock"))
			if err != nil {
				fmt.Fprintf(os.Stderr, "gitura: bridge replies: %v\n", err)
			}
			if held {
				err := r.serve(ctx)
				unlock()
				if errors.Is(err, errNoReplies) {
					return
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(replyRetry):
		}
	}
}

// serve fetches responses and runs each once, until ctx ends or the server turns out to have no replies.
func (r *replies) serve(ctx context.Context) error {
	var swept time.Time
	for ctx.Err() == nil {
		if time.Since(swept) >= sweepEvery {
			swept = time.Now()
			if err := r.sweep(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "gitura: bridge replies: sweep: %v\n", err)
			}
		}
		list, err := r.fetch(ctx)
		if errors.Is(err, errNoReplies) || ctx.Err() != nil {
			return err
		}
		select {
		case <-ctx.Done():
		case <-time.After(r.startAll(ctx, list, err)):
		}
	}
	return ctx.Err()
}

// startAll starts the replies of one fetch, which failed with err, and returns how long to pause before the next.
func (r *replies) startAll(ctx context.Context, list []reply, err error) time.Duration {
	if err != nil {
		fmt.Fprintf(os.Stderr, "gitura: bridge replies: %v\n", err)
		return replyRetry
	}
	started := false
	for _, rep := range list {
		started = r.start(ctx, rep) || started
	}
	if len(list) > 0 && !started {
		// Only responses still running came back: the server answers those at once, so don't spin on it.
		return 2 * time.Second
	}
	return 0
}

// fetch waits on the server for the responses queued for this bridge's client.
func (r *replies) fetch(ctx context.Context) ([]reply, error) {
	req, err := r.request(ctx, http.MethodGet, r.endpoint+"?wait="+strconv.Itoa(replyWait), nil)
	if err != nil {
		return nil, err
	}
	res, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errNoReplies
	default:
		return nil, fmt.Errorf("GET %s: %s", r.endpoint, res.Status)
	}
	var out struct {
		Replies []reply `json:"replies"`
	}
	err = json.NewDecoder(res.Body).Decode(&out)
	return out.Replies, err
}

func (r *replies) request(ctx context.Context, method, target string, body []byte) (*http.Request, error) {
	tok, err := r.token(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// start runs rep in the background unless it is running already, and reports whether it started it. The run
// outlives ctx, so a bridge that is shutting down still reports it.
func (r *replies) start(ctx context.Context, rep reply) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[rep.ID] {
		return false
	}
	r.running[rep.ID] = true
	r.runs.Add(1)
	go func() {
		defer r.runs.Done()
		r.handle(context.WithoutCancel(ctx), rep)
		r.mu.Lock()
		delete(r.running, rep.ID)
		r.mu.Unlock()
	}()
	return true
}

// handle runs rep's reply command, unless its journal shows a run already, and reports how it ended.
func (r *replies) handle(ctx context.Context, rep reply) {
	path := filepath.Join(r.dir, "runs", strconv.FormatInt(rep.ID, 10)+".json")
	var j journal
	switch err := readFile(path, &j); {
	case errors.Is(err, os.ErrNotExist):
		result := r.run(ctx, rep, path)
		j.Result = &result
	case err != nil || j.Result == nil:
		j.Result = &model.RunResult{ExitCode: -1, Stderr: "The bridge stopped while the command ran, so it may have run in part. It was not run again."}
	}
	if err := writeFile(path, j); err != nil {
		fmt.Fprintf(os.Stderr, "gitura: bridge replies: %v\n", err)
	}
	if err := r.report(ctx, rep.ID, *j.Result); err != nil {
		fmt.Fprintf(os.Stderr, "gitura: bridge replies: report %d: %v\n", rep.ID, err)
		return
	}
	_ = os.Remove(path)
}

// run runs rep's reply command with its message on stdin, once its journal is written.
func (r *replies) run(ctx context.Context, rep reply, journalPath string) model.RunResult {
	cmd, err := r.command(rep.ItemID)
	if err == nil {
		err = writeFile(journalPath, journal{})
	}
	if err != nil {
		return model.RunResult{ExitCode: -1, Stderr: err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	return runner.RunArgv(ctx, "Inbox reply", cmd.Argv, cmd.Cwd, rep.Message, nil)
}

// report tells the server how rep's command ended; a reply the server no longer has needs no report.
func (r *replies) report(ctx context.Context, id int64, res model.RunResult) error {
	body, err := json.Marshal(map[string]any{
		"id": id, "exit_code": res.ExitCode, "cancelled": res.Cancelled,
		"stdout": tailBytes(res.Stdout, maxReport), "stderr": tailBytes(res.Stderr, maxReport),
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := r.request(ctx, http.MethodPost, r.endpoint, body)
	if err != nil {
		return err
	}
	res2, err := r.http.Do(req)
	if err != nil {
		return err
	}
	_ = res2.Body.Close()
	if res2.StatusCode/100 != 2 && res2.StatusCode != http.StatusNotFound {
		return fmt.Errorf("POST %s: %s", r.endpoint, res2.Status)
	}
	return nil
}

func tailBytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[len(s)-limit:]
}

// sweep deletes the kept commands of items that are done or gone. A command kept after the list was read
// stays: its item may be too new to be on the list.
func (r *replies) sweep(ctx context.Context) error {
	read := time.Now()
	live, err := r.live(ctx)
	if err != nil {
		return err
	}
	dir := filepath.Join(r.dir, "items")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !stale(e, live, read) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// stale reports whether e keeps the command of an item not in live, written before the list was read.
func stale(e os.DirEntry, live map[string]bool, read time.Time) bool {
	id, ok := strings.CutSuffix(e.Name(), ".json")
	if !ok || live[id] {
		return false
	}
	info, err := e.Info()
	return err == nil && !info.ModTime().After(read)
}
