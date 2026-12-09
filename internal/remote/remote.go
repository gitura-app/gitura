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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/keyring"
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

// Run serves the tools of the gitura server at endpoint on in and out until in ends. The first run signs in
// through open (the browser), and later runs use the token saved in keys.
func Run(ctx context.Context, endpoint string, in io.ReadCloser, out io.WriteCloser, keys keyring.Store, open func(url string) error) error {
	version := "dev"
	if bi, ok := debug.ReadBuildInfo(); ok {
		version = bi.Main.Version
	}
	signIn, err := newSignIn(endpoint, keys, open, http.DefaultClient)
	if err != nil {
		return err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gitura-bridge", Version: version}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, OAuthHandler: signIn, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", endpoint, err)
	}
	defer func() { _ = session.Close() }()

	local := mcp.NewServer(&mcp.Implementation{Name: "gitura", Version: version}, &mcp.ServerOptions{Instructions: session.InitializeResult().Instructions})
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return fmt.Errorf("list %s's tools: %w", endpoint, err)
		}
		local.AddTool(tool, relay(session, tool.Name))
	}
	return local.Run(ctx, &mcp.IOTransport{Reader: in, Writer: out})
}

// relay forwards a call of tool to the server, with local files inlined.
func relay(session *mcp.ClientSession, tool string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := Inline(tool, req.Params.Arguments)
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
		}
		return session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	}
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
