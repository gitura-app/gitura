package inbox

import (
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/guide"
	"app/internal/model"
)

const instructions = `Inbox: post a decision you need from the user, for when you can't ask them in the session, e.g. a
scheduled run. It stays in gitura's inbox until it is handled; posting never opens or raises a window.

1. post_inbox_item with a source (who asks, e.g. "Support ticket sweep"), a title, body_md with the full
   context (drafts in full), and actions: buttons the user can click. Give a key that stays the same across
   runs (e.g. "support:48213") so the next run updates the item instead of adding another. Say where it
   came from: repo ("owner/repo") when it is about a GitHub repository, and session, your own session.
2. Get the answer one of two ways: give reply_command (argv, run without a shell, the answer on its stdin)
   to have gitura run a command that reaches you, or loop on wait_for_inbox_events with the last_seq from
   post_inbox_item. A response event carries the action and the user's reply in message.
3. When the answer asks for a change or a question back, reply_to_inbox_item with the revised draft or your
   answer: it goes under the user's response as a conversation, and the item waits on the user again. Don't
   post the item again for that, which replaces what the user answered. Keep waiting from the last_seq you have.
4. When you have acted on the answer, close_inbox_item with a note on what you did; pass
   done_on_response: true when posting instead if the response settles the item on its own, since an item
   that is done takes no more messages.
wait_for_inbox_events returning no events only means the timeout passed: call it again.`

// MCPTools returns the inbox tools for the guide MCP server.
func MCPTools(store *Store) guide.MCPTools {
	t := tools{store: store}
	return guide.MCPTools{Instructions: instructions, Add: func(s *mcp.Server) {
		mcp.AddTool(s, &mcp.Tool{Name: "post_inbox_item", Description: "Post a decision for the user to the gitura inbox, or update the item with the same key that is not done yet. Never opens a window."}, t.post)
		mcp.AddTool(s, &mcp.Tool{Name: "reply_to_inbox_item", Description: "Answer the user's response in an inbox item, by id or key, keeping the conversation so far. The item opens again for the user's next response. Never opens a window."}, t.reply)
		mcp.AddTool(s, &mcp.Tool{Name: "close_inbox_item", Description: "Mark an inbox item done, by id or key, once you have acted on the user's answer."}, t.close)
		mcp.AddTool(s, &mcp.Tool{Name: "list_inbox_items", Description: "List inbox items, newest first, optionally only one status, source or repo."}, t.list)
		mcp.AddTool(s, &mcp.Tool{Name: "wait_for_inbox_events", Description: "Wait for what happens to inbox items after after_seq: responses, reply command results, closes and dismissals; not your own messages. Returns no events when the timeout passes first."}, t.wait)
	}}
}

type tools struct {
	store *Store
}

type postOut struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	LastSeq int64  `json:"last_seq" jsonschema:"pass to wait_for_inbox_events as after_seq"`
}

func (t tools) post(ctx context.Context, _ *mcp.CallToolRequest, in model.InboxPost) (*mcp.CallToolResult, postOut, error) {
	it, seq, err := t.store.Post(ctx, in)
	if err != nil {
		return nil, postOut{}, err
	}
	return nil, postOut{ID: it.ID, Status: it.Status, LastSeq: seq}, nil
}

type replyIn struct {
	ID  string `json:"id,omitempty" jsonschema:"the item's id; give this or key"`
	Key string `json:"key,omitempty" jsonschema:"the key the item was posted with; give this or id"`
	AgentMessage
}

type replyOut struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// reply returns no last_seq: waiting from its own event would skip a response the user sent just before it.
func (t tools) reply(ctx context.Context, _ *mcp.CallToolRequest, in replyIn) (*mcp.CallToolResult, replyOut, error) {
	if (in.ID == "") == (in.Key == "") {
		return nil, replyOut{}, errors.New("validation: give id or key, not both")
	}
	it, err := t.store.AddMessage(ctx, in.ID+in.Key, in.AgentMessage)
	if err != nil {
		return nil, replyOut{}, err
	}
	return nil, replyOut{ID: it.ID, Status: it.Status}, nil
}

type closeIn struct {
	ID   string `json:"id,omitempty" jsonschema:"the item's id; give this or key"`
	Key  string `json:"key,omitempty" jsonschema:"the key the item was posted with; give this or id"`
	Note string `json:"note,omitempty" jsonschema:"what you did, shown in the item's history"`
}

type closeOut struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (t tools) close(ctx context.Context, _ *mcp.CallToolRequest, in closeIn) (*mcp.CallToolResult, closeOut, error) {
	if (in.ID == "") == (in.Key == "") {
		return nil, closeOut{}, errors.New("validation: give id or key, not both")
	}
	it, err := t.store.Close(ctx, in.ID+in.Key, in.Note)
	if err != nil {
		return nil, closeOut{}, err
	}
	return nil, closeOut{ID: it.ID, Status: it.Status}, nil
}

type listOut struct {
	Items []model.InboxItem `json:"items"`
}

func (t tools) list(ctx context.Context, _ *mcp.CallToolRequest, in ListFilter) (*mcp.CallToolResult, listOut, error) {
	items, err := t.store.List(ctx, in)
	return nil, listOut{Items: items}, err
}

type waitIn struct {
	AfterSeq       int64  `json:"after_seq" jsonschema:"last_seq from post_inbox_item or the previous call; 0 for everything"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"how long to wait for an event, 1-300 (default 50)"`
	ItemID         string `json:"item_id,omitempty" jsonschema:"only this item's events"`
}

type waitOut struct {
	Events  []model.InboxEvent `json:"events"`
	LastSeq int64              `json:"last_seq"`
}

func (t tools) wait(ctx context.Context, _ *mcp.CallToolRequest, in waitIn) (*mcp.CallToolResult, waitOut, error) {
	timeout := time.Duration(min(max(in.TimeoutSeconds, 0), 300)) * time.Second
	if timeout == 0 {
		timeout = 50 * time.Second
	}
	match := func(e model.InboxEvent) bool { return e.Kind != KindMessage }
	if in.ItemID != "" {
		if _, err := t.store.Get(ctx, in.ItemID); err != nil {
			return nil, waitOut{}, err
		}
		match = func(e model.InboxEvent) bool { return e.ItemID == in.ItemID && e.Kind != KindMessage }
	}
	events, last, err := t.store.Wait(ctx, in.AfterSeq, timeout, match)
	return nil, waitOut{Events: events, LastSeq: last}, err
}
