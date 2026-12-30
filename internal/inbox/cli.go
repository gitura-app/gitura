package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"app/internal/model"
)

const cliUsage = `Usage: gitura inbox [--server URL | --local] post   < item.json   (prints the item's id)
       gitura inbox [--server URL | --local] reply <id|key>   < message.json
       gitura inbox [--server URL | --local] close <id|key> [--note text]
       gitura inbox [--server URL | --local] list [--json] [--status open|actioned|done] [--source name]
                                                        [--repo owner/repo]

post reads one item as JSON on stdin: {"source", "title", "body_md", "key", "summary", "links",
"repo", "session": {"app", "id", "url"}, "actions", "allow_reply", "reply_command": {"argv", "cwd"},
"done_on_response"}. A key whose item is not done updates that item.

reply answers the user's response in the item, keeping the conversation so far, and opens it again. It
reads {"body_md", "summary", "actions"} on stdin; without "actions" the item keeps its buttons.

The commands work on this machine's gitura database and never open a window: a running gitura
shows the item within a second, a closed one the next time it opens.

--server URL, or GITURA_SERVER=URL in the environment, works on that gitura server's inbox instead,
signed in as "gitura mcp --server URL" is on this machine (sign in once with "gitura mcp login
--server URL"). A post's reply_command stays on this machine, and the "gitura mcp --server URL"
bridge running here runs it when the user responds; until one runs, the server keeps the response.
--server wins over GITURA_SERVER, and --local uses this machine's database even when GITURA_SERVER
is set.`

// ServerEnv is the environment variable that points `gitura inbox` at a gitura server.
const ServerEnv = "GITURA_SERVER"

// Backend is what `gitura inbox` works on: this machine's Store (Local) or a gitura server's tools.
type Backend interface {
	// PostItem posts p and returns the item's id.
	PostItem(ctx context.Context, p model.InboxPost) (string, error)
	// ReplyItem adds m to the conversation of the item with id or key ref and returns the item's id.
	ReplyItem(ctx context.Context, ref string, m AgentMessage) (string, error)
	// CloseItem marks the item with id or key ref done, with note, and returns its id.
	CloseItem(ctx context.Context, ref, note string) (string, error)
	// ListItems lists the items f matches, newest first.
	ListItems(ctx context.Context, f ListFilter) ([]model.InboxItem, error)
}

// Local is the Backend of store.
func Local(store *Store) Backend { return local{store} }

type local struct{ s *Store }

// PostItem posts p to the store.
func (l local) PostItem(ctx context.Context, p model.InboxPost) (string, error) {
	it, _, err := l.s.Post(ctx, p)
	return it.ID, err
}

// ReplyItem adds m to the store's item ref.
func (l local) ReplyItem(ctx context.Context, ref string, m AgentMessage) (string, error) {
	it, err := l.s.AddMessage(ctx, ref, m)
	return it.ID, err
}

// CloseItem closes the store's item ref.
func (l local) CloseItem(ctx context.Context, ref, note string) (string, error) {
	it, err := l.s.Close(ctx, ref, note)
	return it.ID, err
}

// ListItems lists the store's items f matches.
func (l local) ListItems(ctx context.Context, f ListFilter) ([]model.InboxItem, error) {
	return l.s.List(ctx, f)
}

// Target splits the server selection off `gitura inbox`'s args: the server to work on, "" for this
// machine's database, and the command's args. --server or --local beats def, which is read only without either;
// both is bad usage. A bad selection, or def failing, returns the exit code to stop with, after writing why to stderr.
func Target(args []string, def func() (string, error), stderr io.Writer) (server string, rest []string, code int) {
	fs := flag.NewFlagSet("gitura inbox", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	flagServer := fs.String("server", "", "")
	flagLocal := fs.Bool("local", false, "")
	err := fs.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return "", []string{"--help"}, -1
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "gitura inbox: %v\n\n%s\n", err, cliUsage)
		return "", nil, 2
	case *flagLocal && *flagServer != "":
		_, _ = fmt.Fprintf(stderr, "gitura inbox: give --server or --local, not both\n\n%s\n", cliUsage)
		return "", nil, 2
	case *flagLocal:
		return "", fs.Args(), -1
	case *flagServer != "":
		return *flagServer, fs.Args(), -1
	}
	server, err = def()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gitura inbox: %v\n", err)
		return "", nil, 1
	}
	return server, fs.Args(), -1
}

// RunCLI runs `gitura inbox` with args (after "inbox" and the server selection) against b and returns the exit
// code: 0 on success, 1 when the command failed, 2 for bad usage.
func RunCLI(ctx context.Context, b Backend, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, cliUsage)
		return 2
	}
	var err error
	switch args[0] {
	case "post":
		err = cliPost(ctx, b, args[1:], stdin, stdout)
	case "reply":
		err = cliReply(ctx, b, args[1:], stdin, stdout)
	case "close":
		err = cliClose(ctx, b, args[1:], stdout)
	case "list":
		err = cliList(ctx, b, args[1:], stdout)
	case "-h", "--help", "help":
		_, _ = fmt.Fprintln(stdout, cliUsage)
		return 0
	default:
		err = usageError(fmt.Sprintf("unknown command %q", args[0]))
	}
	if ue, ok := errors.AsType[usageError](err); ok {
		_, _ = fmt.Fprintf(stderr, "gitura inbox: %s\n\n%s\n", string(ue), cliUsage)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gitura inbox: %v\n", err)
		return 1
	}
	return 0
}

type usageError string

func (e usageError) Error() string { return string(e) }

func cliPost(ctx context.Context, b Backend, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) > 0 {
		return usageError("post takes no arguments; pass the item as JSON on stdin")
	}
	p, err := readJSON[model.InboxPost](stdin, "item")
	if err != nil {
		return err
	}
	id, err := b.PostItem(ctx, p)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, id)
	return err
}

func cliReply(ctx context.Context, b Backend, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 1 {
		return usageError("reply takes one item id or key; pass the message as JSON on stdin")
	}
	m, err := readJSON[AgentMessage](stdin, "message")
	if err != nil {
		return err
	}
	id, err := b.ReplyItem(ctx, args[0], m)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, id)
	return err
}

func readJSON[T any](stdin io.Reader, what string) (T, error) {
	var v T
	data, err := io.ReadAll(io.LimitReader(stdin, MaxPostBytes+1))
	if err != nil {
		return v, err
	}
	if len(data) > MaxPostBytes {
		return v, fmt.Errorf("validation: the %s is larger than %d bytes", what, MaxPostBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("validation: the %s on stdin is not valid JSON: %w", what, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return v, fmt.Errorf("validation: stdin has more than one JSON object; give only the %s", what)
	}
	return v, nil
}

func cliClose(ctx context.Context, b Backend, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("close", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	note := fs.String("note", "", "")
	// flag stops at the first argument, so the item may sit before or after --note.
	var refs []string
	for {
		if err := fs.Parse(args); err != nil {
			return usageError(err.Error())
		}
		if fs.NArg() == 0 {
			break
		}
		refs, args = append(refs, fs.Arg(0)), fs.Args()[1:]
	}
	if len(refs) != 1 {
		return usageError("close takes one item id or key")
	}
	id, err := b.CloseItem(ctx, refs[0], *note)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, id)
	return err
}

func cliList(ctx context.Context, b Backend, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "")
	var f ListFilter
	fs.StringVar(&f.Status, "status", "", "")
	fs.StringVar(&f.Source, "source", "", "")
	fs.StringVar(&f.Repo, "repo", "", "")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	if fs.NArg() > 0 {
		return usageError("list takes no arguments besides its flags")
	}
	items, err := b.ListItems(ctx, f)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(items)
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tSTATUS\tSOURCE\tTITLE")
	for _, it := range items {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", it.ID, it.Status, it.Source, it.Title)
	}
	return w.Flush()
}
