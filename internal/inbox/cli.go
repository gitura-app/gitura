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

	"gitura/internal/model"
)

const cliUsage = `Usage: gitura inbox post                       < item.json   (prints the item's id)
       gitura inbox close <id|key> [--note text]
       gitura inbox list [--json] [--status open|actioned|done] [--source name]

post reads one item as JSON on stdin: {"source", "title", "body_md", "key", "summary", "links",
"actions", "allow_reply", "reply_command": {"argv", "cwd"}, "done_on_response"}. A key whose item
is not done updates that item. Posting writes to gitura's database and never opens a window: a
running gitura shows the item within a second, a closed one the next time it opens.`

// RunCLI runs `gitura inbox` with args (after "inbox") against store and returns the exit code: 0 on
// success, 1 when the command failed, 2 for bad usage.
func RunCLI(ctx context.Context, store *Store, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, cliUsage)
		return 2
	}
	var err error
	switch args[0] {
	case "post":
		err = cliPost(ctx, store, args[1:], stdin, stdout)
	case "close":
		err = cliClose(ctx, store, args[1:], stdout)
	case "list":
		err = cliList(ctx, store, args[1:], stdout)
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

func cliPost(ctx context.Context, store *Store, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) > 0 {
		return usageError("post takes no arguments; pass the item as JSON on stdin")
	}
	data, err := io.ReadAll(io.LimitReader(stdin, MaxPostBytes+1))
	if err != nil {
		return err
	}
	if len(data) > MaxPostBytes {
		return fmt.Errorf("validation: the item is larger than %d bytes", MaxPostBytes)
	}
	var p model.InboxPost
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return fmt.Errorf("validation: the item on stdin is not valid JSON: %w", err)
	}
	it, _, err := store.Post(ctx, p)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, it.ID)
	return err
}

func cliClose(ctx context.Context, store *Store, args []string, stdout io.Writer) error {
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
	ref := refs[0]
	it, err := store.Close(ctx, ref, *note)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, it.ID)
	return err
}

func cliList(ctx context.Context, store *Store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "")
	status := fs.String("status", "", "")
	source := fs.String("source", "", "")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	if fs.NArg() > 0 {
		return usageError("list takes no arguments besides its flags")
	}
	items, err := store.List(ctx, *status, *source)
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
