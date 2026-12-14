// Package remote is `gitura mcp --server`, the remote bridge: a stdio MCP server that relays a local agent's
// tool calls to a gitura server's /mcp, signed in with MCP sign-in and its token kept in the local keyring. It
// runs on the agent's machine, so it reads the files that html_path and tour_path name and sends their content.
package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/keyring"
	"app/internal/model"
)

// maxInline caps a file the bridge reads for a tool call; the server applies the tools' own, smaller caps.
const maxInline = 8 << 20

// Endpoint returns the MCP endpoint of the gitura server at server: its /mcp unless server names a path.
func Endpoint(server string) (string, error) {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("--server %q: give the gitura server's URL, such as https://gitura.example.com", server)
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/mcp"
	}
	return u.String(), nil
}

// Run serves the tools of the gitura server at endpoint on in and out until in ends or ctx does, then waits
// for the inbox reply commands it runs to end and report, unless runs ends first, which stops them. The first
// run signs in through open (the browser), and later runs use the token saved in keys. The browser comes back
// to callbackPort on 127.0.0.1, or to a free port when it is 0. opened, when not nil, runs after the agent
// starts a guided review or design grill, to bring up the app that shows it.
func Run(ctx, runs context.Context, endpoint string, in io.ReadCloser, out io.WriteCloser, keys keyring.Store, open func(url string) error, callbackPort int, opened func()) error {
	version := version()
	signIn, err := newSignIn(endpoint, keys, open, http.DefaultClient, callbackPort)
	if err != nil {
		return err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gitura-bridge", Version: version}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, OAuthHandler: signIn, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", endpoint, err)
	}
	defer func() { _ = session.Close() }()

	rep, err := newReplies(runs, endpoint, signIn.accessToken, liveItems(session), &http.Client{Timeout: (replyWait + 20) * time.Second})
	if err != nil {
		return err
	}
	local := mcp.NewServer(&mcp.Implementation{Name: "gitura", Version: version}, &mcp.ServerOptions{Instructions: session.InitializeResult().Instructions})
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return fmt.Errorf("list %s's tools: %w", endpoint, err)
		}
		local.AddTool(tool, relay(session, tool.Name, rep, opened))
	}
	pollCtx, stop := context.WithCancel(ctx)
	polled := make(chan struct{})
	go func() {
		defer close(polled)
		rep.poll(pollCtx)
	}()
	err = local.Run(ctx, &mcp.IOTransport{Reader: in, Writer: out})
	stop()
	<-polled
	rep.runs.Wait()
	return err
}

func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		return bi.Main.Version
	}
	return "dev"
}

// relay forwards a call of tool to the server, with local files inlined and a post's reply command kept here;
// opened runs after tool starts a guided review or design grill.
func relay(session *mcp.ClientSession, tool string, rep *replies, opened func()) mcp.ToolHandler {
	shown := shownBy(tool, opened)
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := Inline(tool, req.Params.Arguments)
		var cmd *model.InboxReplyCommand
		if err == nil && tool == "post_inbox_item" {
			args, cmd, err = StripReply(args)
		}
		if err != nil {
			return toolError(err.Error()), nil
		}
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError {
			return res, err
		}
		shown()
		if tool != "post_inbox_item" {
			return res, nil
		}
		if err := rep.keep(res, cmd); err != nil {
			return toolError(fmt.Sprintf("the item was posted, but this machine could not keep its reply command: %v", err)), nil
		}
		return res, nil
	}
}

// shownBy returns what runs after a call of tool succeeds: opened when tool starts a guided review or design
// grill, which the app shows, else nothing.
func shownBy(tool string, opened func()) func() {
	if opened == nil || (tool != "start_review" && tool != "start_grill") {
		return func() {}
	}
	return opened
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// localFiles maps a tool to its parameter that names a file on this machine and the one that takes its content.
var localFiles = map[string][2]string{
	"set_visual":   {"html_path", "html"},
	"start_review": {"tour_path", "tour_json"},
}

// Inline returns a tool call's arguments with the file its path parameter names read into the parameter that
// takes the content instead, since the server can't read this machine's files.
func Inline(tool string, args json.RawMessage) (json.RawMessage, error) {
	names, ok := localFiles[tool]
	if !ok || len(args) == 0 {
		return args, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(args, &fields); err != nil {
		return nil, fmt.Errorf("validation: arguments: %w", err)
	}
	var path string
	if raw, set := fields[names[0]]; !set || json.Unmarshal(raw, &path) != nil || path == "" {
		return args, nil
	}
	if _, set := fields[names[1]]; set {
		return nil, fmt.Errorf("validation: give %s or %s, not both", names[1], names[0])
	}
	content, err := readLocal(names[0], path)
	if err != nil {
		return nil, err
	}
	if fields[names[1]], err = json.Marshal(content); err != nil {
		return nil, err
	}
	delete(fields, names[0])
	return json.Marshal(fields)
}

func readLocal(param, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("validation: %s %q must be absolute", param, path)
	}
	// #nosec G304 -- the agent runs as this user and names a file it could read anyway; the size is capped.
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("notfound: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxInline+1))
	if err != nil {
		return "", fmt.Errorf("io: %w", err)
	}
	if len(b) > maxInline {
		return "", fmt.Errorf("validation: %s is larger than %d MiB", path, maxInline>>20)
	}
	return string(b), nil
}

// liveItems returns the IDs of the user's inbox items that are not done, through session's list_inbox_items.
func liveItems(session *mcp.ClientSession) func(context.Context) (map[string]bool, error) {
	return func(ctx context.Context) (map[string]bool, error) {
		live := map[string]bool{}
		for _, status := range []string{"open", "actioned"} {
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_inbox_items", Arguments: map[string]any{"status": status}})
			if err != nil {
				return nil, err
			}
			if res.IsError {
				return nil, fmt.Errorf("list_inbox_items: %v", res.Content)
			}
			var out struct {
				Items []struct {
					ID string `json:"id"`
				} `json:"items"`
			}
			if err := decodeResult(res, &out); err != nil {
				return nil, err
			}
			for _, it := range out.Items {
				live[it.ID] = true
			}
		}
		return live, nil
	}
}
