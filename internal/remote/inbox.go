package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/inbox"
	"app/internal/keyring"
	"app/internal/model"
)

// Inbox is `gitura inbox --server`: the inbox commands as calls of a gitura server's tools, signed in as this
// machine's remote bridge. A post's reply command stays here, in the bridge's state, for the bridge to run.
type Inbox struct {
	endpoint string
	keys     keyring.Store
	session  *mcp.ClientSession
}

// NewInbox returns the inbox of the gitura server at endpoint, signed in with the sign-in keys holds for it.
// It connects on the first command.
func NewInbox(endpoint string, keys keyring.Store) *Inbox {
	return &Inbox{endpoint: endpoint, keys: keys}
}

// Close ends the connection to the server.
func (i *Inbox) Close() error {
	if i.session == nil {
		return nil
	}
	return i.session.Close()
}

// PostItem posts p and returns the item's id, keeping p's reply command on this machine.
func (i *Inbox) PostItem(ctx context.Context, p model.InboxPost) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	args, cmd, err := StripReply(raw)
	if err != nil {
		return "", err
	}
	res, err := i.call(ctx, "post_inbox_item", args)
	if err != nil {
		return "", err
	}
	dir, err := replyDir(i.endpoint)
	if err == nil {
		err = (&replies{dir: dir}).keep(res, cmd)
	}
	if err != nil {
		return "", fmt.Errorf("the item was posted, but this machine could not keep its reply command: %w", err)
	}
	return resultID(res)
}

// ReplyItem adds m to the conversation of the item with id or key ref and returns the item's id.
func (i *Inbox) ReplyItem(ctx context.Context, ref string, m inbox.AgentMessage) (string, error) {
	// Like close_inbox_item, reply_to_inbox_item looks ref up as an id or a key, whichever field carries it.
	res, err := i.call(ctx, "reply_to_inbox_item", struct {
		ID string `json:"id"`
		inbox.AgentMessage
	}{ref, m})
	if err != nil {
		return "", err
	}
	return resultID(res)
}

// CloseItem marks the item with id or key ref done, with note, and returns its id.
func (i *Inbox) CloseItem(ctx context.Context, ref, note string) (string, error) {
	// close_inbox_item looks ref up as an id or a key, whichever field carries it.
	res, err := i.call(ctx, "close_inbox_item", map[string]string{"id": ref, "note": note})
	if err != nil {
		return "", err
	}
	return resultID(res)
}

// ListItems lists the items f matches, newest first.
func (i *Inbox) ListItems(ctx context.Context, f inbox.ListFilter) ([]model.InboxItem, error) {
	res, err := i.call(ctx, "list_inbox_items", f)
	if err != nil {
		return nil, err
	}
	var out struct {
		Items []model.InboxItem `json:"items"`
	}
	if err := decodeResult(res, &out); err != nil {
		return nil, err
	}
	if out.Items == nil {
		out.Items = []model.InboxItem{}
	}
	return out.Items, nil
}

// call calls tool with args, a tool error coming back as the error.
func (i *Inbox) call(ctx context.Context, tool string, args any) (*mcp.CallToolResult, error) {
	if err := i.connect(ctx); err != nil {
		return nil, err
	}
	res, err := i.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i.endpoint, err)
	}
	if res.IsError {
		var msg []string
		for _, c := range res.Content {
			if t, ok := c.(*mcp.TextContent); ok {
				msg = append(msg, t.Text)
			}
		}
		return nil, errors.New(strings.Join(msg, "\n"))
	}
	return res, nil
}

// connect connects to the server with the saved sign-in. It never opens a browser: with no usable sign-in it
// says how to make one.
func (i *Inbox) connect(ctx context.Context) error {
	if i.session != nil {
		return nil
	}
	signIn, err := newSignIn(i.endpoint, i.keys, nil, http.DefaultClient, 0)
	if err != nil {
		return err
	}
	if signIn.saved != nil && signIn.saved.Token != nil {
		client := mcp.NewClient(&mcp.Implementation{Name: "gitura-inbox", Version: version()}, nil)
		i.session, err = client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: i.endpoint, OAuthHandler: signIn, DisableStandaloneSSE: true}, nil)
	} else {
		err = ErrSignInNeeded
	}
	if errors.Is(err, ErrSignInNeeded) {
		return fmt.Errorf("not signed in to %s: sign in once with `gitura mcp login --server %s`, as the user the bridge runs as", i.endpoint, i.endpoint)
	}
	if err != nil {
		return fmt.Errorf("connect to %s: %w", i.endpoint, err)
	}
	return nil
}

func resultID(res *mcp.CallToolResult) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if err := decodeResult(res, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("the server answered no item id (%v)", res.StructuredContent)
	}
	return out.ID, nil
}

// decodeResult decodes res's structured content into out.
func decodeResult(res *mcp.CallToolResult, out any) error {
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}
