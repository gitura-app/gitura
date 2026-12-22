package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/rate"

	"app/internal/grill"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/prtools"
	"app/models"
)

// AgentLimits are the server build's limits on a user's agents; a zero field is no limit.
type AgentLimits struct {
	// MaxWaitSeconds caps how long a wait_for_* call blocks.
	MaxWaitSeconds int
	// PRCallsPerMinute caps the calls that read pull requests from GitHub.
	PRCallsPerMinute int
}

// AgentServer returns the MCP server a's user's agents reach at the server build's /mcp: a's stores, with
// the tool parameters that would read the server's files or run commands on it refused, within limits.
func AgentServer(a *App, limits AgentLimits) *mcp.Server {
	a.agentsOnce.Do(func() {
		a.agents = a.newMCPServer(a.openGuide, a.openGrill)
		a.agents.AddReceivingMiddleware(refuseServerSide, capWait(limits.MaxWaitSeconds), a.guardPRs(limits.PRCallsPerMinute), bridgeReply)
	})
	return a.agents
}

// newMCPServer returns the MCP server with every agent feature of a; openGuide and openGrill show one to the user.
func (a *App) newMCPServer(openGuide, openGrill func(id string)) *mcp.Server {
	prs := prtools.MCPTools(prtools.Workspace{Reviews: a.Reviews(), Proposals: a.proposals, Statuses: a.PRStatuses})
	server := guide.NewMCPServer(a.guides, openGuide, grill.MCPTools(a.grills, openGrill), inbox.MCPTools(a.inbox), prs)
	server.AddReceivingMiddleware(beforePRTools(func() error {
		_, err := a.accountProposals()
		return err
	}))
	return server
}

// beforePRTools runs check before each pull request tool, whose error answers the call instead.
func beforePRTools(check func() error) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if call, ok := req.(*mcp.CallToolRequest); ok && call.Params != nil && slices.Contains(prtools.Tools, call.Params.Name) {
				if err := check(); err != nil {
					return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
				}
			}
			return next(ctx, method, req)
		}
	}
}

// errNoPRScope refuses the pull request tools to a sign-in the user made before the consent page mentioned them.
var errNoPRScope = errors.New("auth: this sign-in can't read pull requests, as it is older than that feature; ask the user to sign you out in gitura under Settings, Agents (or, for gitura mcp on their computer, to disconnect and connect the server in the app), then sign in again")

// guardPRs refuses the pull request tools to sign-ins without the scope for them, and counts the others' calls
// against perMinute.
func (a *App) guardPRs(perMinute int) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok || call.Params == nil || !slices.Contains(prtools.Tools, call.Params.Name) {
				return next(ctx, method, req)
			}
			var err error
			if !readsPRs(call) {
				err = errNoPRScope
			} else if perMinute > 0 && !strings.HasPrefix(call.Params.Name, "wait_for_") {
				_, err = rate.Attempt(ctx, fmt.Sprintf("mcp-prs:%d", a.user), rate.PerMinute(perMinute))
			}
			if err != nil {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
			}
			return next(ctx, method, req)
		}
	}
}

func readsPRs(call *mcp.CallToolRequest) bool {
	if call.Extra == nil || call.Extra.TokenInfo == nil {
		return false
	}
	reads, _ := call.Extra.TokenInfo.Extra[ReadsPRsKey].(bool)
	return reads
}

// InboxOf returns a's inbox store, for the server build's bridge replies endpoint.
func InboxOf(a *App) (*inbox.Store, error) {
	return a.inboxStore()
}

// ClientIDKey is the key of the OAuth client's ID in an MCP request's auth.TokenInfo.Extra.
const ClientIDKey = "client_id"

// ReadsPRsKey is the key there of whether the sign-in may read the user's pull requests, a bool.
const ReadsPRsKey = "reads_prs"

// serverRefused maps each tool parameter the server build refuses to why, and what to send instead.
var serverRefused = map[string]string{
	"reply_command": "validation: reply_command is not available when connected straight to a gitura server, which never runs commands for you; connect through `gitura mcp --server`, which keeps the command on your machine and runs it there, or loop on wait_for_inbox_events for the answer",
	"html_path":     "validation: html_path is not available on a gitura server, which can't read your files; send the page in html, or connect through `gitura mcp --server`, which sends the file for you",
	"tour_path":     "validation: tour_path is not available on a gitura server, which can't read your files; send the file's content in tour_json, or connect through `gitura mcp --server`, which sends the file for you",
}

// refuseServerSide answers a tool call that sets a parameter in serverRefused with a tool error.
func refuseServerSide(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := req.(*mcp.CallToolRequest)
		if !ok || call.Params == nil {
			return next(ctx, method, req)
		}
		var args map[string]json.RawMessage
		if json.Unmarshal(call.Params.Arguments, &args) != nil {
			return next(ctx, method, req)
		}
		for name, v := range args {
			if msg, refused := serverRefused[name]; refused && string(v) != "null" && string(v) != `""` {
				return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}, nil
			}
		}
		return next(ctx, method, req)
	}
}

// capWait lowers a wait_for_* call's timeout_seconds to maxWait, and sets it when the call leaves it to the
// tool's default: a host's proxy ends a request that outlasts its own timeout, and the agent would see a
// failure instead of an empty wait to repeat.
func capWait(maxWait int) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if maxWait > 0 && ok && call.Params != nil && strings.HasPrefix(call.Params.Name, "wait_for_") {
				if capped, changed := cappedWait(call.Params.Arguments, maxWait); changed {
					call.Params.Arguments = capped
				}
			}
			return next(ctx, method, req)
		}
	}
}

// cappedWait returns args with timeout_seconds at most maxWait, and whether it changed them.
func cappedWait(args json.RawMessage, maxWait int) (json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(args, &fields) != nil {
		return args, false
	}
	var asked int
	if raw, set := fields["timeout_seconds"]; set && json.Unmarshal(raw, &asked) != nil {
		return args, false
	}
	if asked > 0 && asked <= maxWait {
		return args, false
	}
	fields["timeout_seconds"] = json.RawMessage(strconv.Itoa(maxWait))
	capped, err := json.Marshal(fields)
	if err != nil {
		return args, false
	}
	return capped, true
}

// bridgeReply takes post_inbox_item's bridge_reply, which `gitura mcp --server` sends in place of the
// reply_command it keeps, off the call and has the item's responses queued for the caller's OAuth client.
func bridgeReply(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := req.(*mcp.CallToolRequest)
		if !ok || call.Params == nil || call.Params.Name != "post_inbox_item" {
			return next(ctx, method, req)
		}
		var args map[string]json.RawMessage
		if json.Unmarshal(call.Params.Arguments, &args) != nil {
			return next(ctx, method, req)
		}
		raw, set := args[inbox.BridgeReplyArg]
		if !set {
			return next(ctx, method, req)
		}
		delete(args, inbox.BridgeReplyArg)
		stripped, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		call.Params.Arguments = stripped
		if string(raw) != "true" {
			return next(ctx, method, req)
		}
		host, err := replyHost(ctx, call)
		if err != nil {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
		}
		return next(inbox.WithReplyHost(ctx, host), method, req)
	}
}

// replyHost is the bridge making call: its OAuth client and that client's name.
func replyHost(ctx context.Context, call *mcp.CallToolRequest) (inbox.ReplyHost, error) {
	var client string
	if call.Extra != nil && call.Extra.TokenInfo != nil {
		client, _ = call.Extra.TokenInfo.Extra[ClientIDKey].(string)
	}
	if client == "" {
		return inbox.ReplyHost{}, errors.New("validation: bridge_reply needs MCP sign-in")
	}
	c, err := models.FindOAuthClient(ctx, client)
	if err != nil {
		return inbox.ReplyHost{}, err
	}
	return inbox.ReplyHost{Client: client, Name: c.Name}, nil
}
