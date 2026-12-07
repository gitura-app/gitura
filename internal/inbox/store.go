// Package inbox keeps the decisions agents and scripts ask the user for: the SQLite store with its event
// log, the MCP tools, the `gitura inbox` command line, and running an item's reply command.
package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"gitura/internal/db"
	"gitura/internal/guide"
	"gitura/internal/model"
)

// Item statuses.
const (
	StatusOpen     = "open"
	StatusActioned = "actioned"
	StatusDone     = "done"
)

// Event kinds in the inbox log.
const (
	KindPosted    = "posted"
	KindReposted  = "reposted"
	KindResponse  = "response"
	KindCommand   = "command"
	KindClosed    = "closed"
	KindDismissed = "dismissed"
)

// timeLayout has a fixed width so stored timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// maxErrorBytes caps the tail of a failed reply command's stderr kept in its event.
const maxErrorBytes = 2000

// ErrNotFound is returned for an item that does not exist.
var ErrNotFound = errors.New("notfound: no such inbox item")

// eventData is what an inbox_event's data column holds.
type eventData struct {
	ActionID    string `json:"action_id,omitempty"`
	ActionLabel string `json:"action_label,omitempty"`
	Text        string `json:"text,omitempty"`
	Message     string `json:"message,omitempty"`
	ExitCode    int    `json:"exit_code,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Store keeps inbox items in the app's SQLite database and wakes waiters when the log grows.
type Store struct {
	sql *sql.DB
	q   *db.Queries
	now func() time.Time

	mu   sync.Mutex
	wake chan struct{}
	// OnChange, when set, is called after every change to an item, outside any lock; "" is items being added.
	OnChange func(itemID string)
}

// NewStore returns a Store over sqlDB, which must have the schema applied (see db.Open).
func NewStore(sqlDB *sql.DB) *Store {
	return &Store{sql: sqlDB, q: db.New(sqlDB), now: time.Now, wake: make(chan struct{})}
}

func (s *Store) stamp() string {
	return s.now().UTC().Format(timeLayout)
}

// Post adds an item, or, when its key names an item that is not done, replaces that item's content and
// opens it again. It returns the item and the seq of the event it logged.
func (s *Store) Post(ctx context.Context, p model.InboxPost) (model.InboxItem, int64, error) {
	p, err := normalize(p)
	if err != nil {
		return model.InboxItem{}, 0, err
	}
	links, actions, command, err := encodePost(p)
	if err != nil {
		return model.InboxItem{}, 0, err
	}
	var id string
	var seq int64
	created := false
	err = s.tx(ctx, func(q *db.Queries) error {
		var err error
		id, seq, created, err = s.upsert(ctx, q, p, links, actions, command)
		return err
	})
	if err != nil {
		return model.InboxItem{}, 0, err
	}
	if created {
		s.changed("")
	}
	s.changed(id)
	it, err := s.Get(ctx, id)
	return it, seq, err
}

// upsert replaces the content of the item p's key names when it is not done, else inserts a new item, and logs
// which it did. It returns the item's id, the event's seq and whether the item is new.
func (s *Store) upsert(ctx context.Context, q *db.Queries, p model.InboxPost, links, actions, command string) (string, int64, bool, error) {
	now := s.stamp()
	live, err := q.GetLiveInboxItemByKey(ctx, p.Key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, err
	}
	if p.Key != "" && err == nil {
		err = q.ReplaceInboxItem(ctx, db.ReplaceInboxItemParams{
			Source: p.Source, Title: p.Title, Summary: p.Summary, BodyMd: p.BodyMD, Links: links, Actions: actions,
			AllowReply: *p.AllowReply, ReplyCommand: command, DoneOnResponse: p.DoneOnResponse, CreatedAt: now, UpdatedAt: now, ID: live.ID,
		})
		if err != nil {
			return "", 0, false, err
		}
		seq, err := appendEvent(ctx, q, live.ID, KindReposted, eventData{}, now)
		return live.ID, seq, false, err
	}
	id := uuid.NewString()
	err = q.InsertInboxItem(ctx, db.InsertInboxItemParams{
		ID: id, Key: p.Key, Source: p.Source, Title: p.Title, Summary: p.Summary, BodyMd: p.BodyMD, Links: links, Actions: actions,
		AllowReply: *p.AllowReply, ReplyCommand: command, DoneOnResponse: p.DoneOnResponse, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return "", 0, false, err
	}
	seq, err := appendEvent(ctx, q, id, KindPosted, eventData{}, now)
	return id, seq, true, err
}

func encodePost(p model.InboxPost) (links, actions, command string, err error) {
	l, err := json.Marshal(p.Links)
	if err != nil {
		return "", "", "", err
	}
	a, err := json.Marshal(p.Actions)
	if err != nil {
		return "", "", "", err
	}
	if p.ReplyCommand != nil {
		c, err := json.Marshal(p.ReplyCommand)
		if err != nil {
			return "", "", "", err
		}
		command = string(c)
	}
	return string(l), string(a), command, nil
}

// Response is what the user sent on an item: the event logged and the message for the agent. Command is
// the reply command to run with Message, nil when agents pull responses instead.
type Response struct {
	Item    model.InboxItem
	Seq     int64
	Message string
	Command *model.InboxReplyCommand
}

// Respond logs the user's response to an item that is not done: an action, free text, or both. Without a
// reply command the response has reached the agent once logged, so the item moves to actioned, or done when
// it was posted with done_on_response; with one, Deliver moves it once the command succeeds.
func (s *Store) Respond(ctx context.Context, id, actionID, text string) (Response, error) {
	text = strings.TrimSpace(text)
	if err := checkLen("reply", text, maxMarkdown); err != nil {
		return Response{}, err
	}
	var out Response
	err := s.tx(ctx, func(q *db.Queries) error {
		it, err := s.item(ctx, q, id)
		if err != nil {
			return err
		}
		action, err := checkResponse(it, actionID, text)
		if err != nil {
			return err
		}
		out.Message = Message(it, action, text)
		d := eventData{Text: text, Message: out.Message}
		if action != nil {
			d.ActionID, d.ActionLabel = action.ID, action.Label
		}
		now := s.stamp()
		if out.Seq, err = appendEvent(ctx, q, id, KindResponse, d, now); err != nil {
			return err
		}
		out.Command = it.ReplyCommand
		if it.ReplyCommand != nil {
			return q.TouchInboxItem(ctx, db.TouchInboxItemParams{UpdatedAt: now, ID: id})
		}
		return q.SetInboxItemStatus(ctx, db.SetInboxItemStatusParams{Status: reached(it), UpdatedAt: now, ID: id})
	})
	if err != nil {
		return Response{}, err
	}
	s.changed(id)
	out.Item, err = s.Get(ctx, id)
	return out, err
}

func checkResponse(it model.InboxItem, actionID, text string) (*model.InboxAction, error) {
	if it.Status == StatusDone {
		return nil, errors.New("validation: this item is done")
	}
	if text != "" && !it.AllowReply {
		return nil, errors.New("validation: this item takes no reply")
	}
	if actionID == "" {
		if text == "" {
			return nil, errors.New("validation: choose an action or write a reply")
		}
		return nil, nil
	}
	i := slices.IndexFunc(it.Actions, func(a model.InboxAction) bool { return a.ID == actionID })
	if i < 0 {
		return nil, fmt.Errorf("validation: the item has no action %q", actionID)
	}
	return &it.Actions[i], nil
}

// reached is the status an item moves to once a response reaches its agent.
func reached(it model.InboxItem) string {
	if it.DoneOnResponse {
		return StatusDone
	}
	return StatusActioned
}

// RecordCommand logs how an item's reply command ended. Success moves the item to actioned, or done when
// it was posted with done_on_response; a failure leaves it as it was, with the error in its log.
func (s *Store) RecordCommand(ctx context.Context, id string, r model.RunResult) error {
	d := eventData{ExitCode: r.ExitCode}
	failed := r.ExitCode != 0 || r.Cancelled
	if failed {
		d.Error = commandError(r)
	}
	err := s.tx(ctx, func(q *db.Queries) error {
		it, err := s.item(ctx, q, id)
		if err != nil {
			return err
		}
		now := s.stamp()
		if _, err := appendEvent(ctx, q, id, KindCommand, d, now); err != nil {
			return err
		}
		if failed || it.Status == StatusDone {
			return q.TouchInboxItem(ctx, db.TouchInboxItemParams{UpdatedAt: now, ID: id})
		}
		return q.SetInboxItemStatus(ctx, db.SetInboxItemStatusParams{Status: reached(it), UpdatedAt: now, ID: id})
	})
	if err == nil {
		s.changed(id)
	}
	return err
}

// commandError is why a reply command failed, from the end of its stderr.
func commandError(r model.RunResult) string {
	if r.Cancelled {
		return "The command was stopped."
	}
	msg := strings.TrimSpace(r.Stderr)
	if len(msg) > maxErrorBytes {
		msg = "…" + msg[len(msg)-maxErrorBytes:]
	}
	if msg == "" {
		msg = fmt.Sprintf("The command exited with code %d.", r.ExitCode)
	}
	return msg
}

// Close marks the item ref names, by id or by key, done with note in its log. An item already done is
// returned as it is; a key names its item that is not done, else its latest one.
func (s *Store) Close(ctx context.Context, ref, note string) (model.InboxItem, error) {
	ref, note = strings.TrimSpace(ref), strings.TrimSpace(note)
	if err := checkLen("note", note, maxMarkdown); err != nil {
		return model.InboxItem{}, err
	}
	var id string
	err := s.tx(ctx, func(q *db.Queries) error {
		r, err := lookup(ctx, q, ref)
		if err != nil || r.Status == StatusDone {
			id = r.ID
			return err
		}
		id = r.ID
		return s.finish(ctx, q, id, KindClosed, note)
	})
	if err != nil {
		return model.InboxItem{}, err
	}
	s.changed(id)
	return s.Get(ctx, id)
}

// Dismiss marks an item done without running its reply command; agents waiting on the log see a dismissed event.
// An item already done is left alone.
func (s *Store) Dismiss(ctx context.Context, id string) error {
	err := s.tx(ctx, func(q *db.Queries) error {
		it, err := s.item(ctx, q, id)
		if err != nil || it.Status == StatusDone {
			return err
		}
		return s.finish(ctx, q, id, KindDismissed, "")
	})
	if err == nil {
		s.changed(id)
	}
	return err
}

func (s *Store) finish(ctx context.Context, q *db.Queries, id, kind, note string) error {
	now := s.stamp()
	if _, err := appendEvent(ctx, q, id, kind, eventData{Text: note}, now); err != nil {
		return err
	}
	return q.SetInboxItemStatus(ctx, db.SetInboxItemStatusParams{Status: StatusDone, UpdatedAt: now, ID: id})
}

// lookup finds an item by id, else by key: the one that is not done, else the latest.
func lookup(ctx context.Context, q *db.Queries, ref string) (db.InboxItem, error) {
	if ref == "" {
		return db.InboxItem{}, errors.New("validation: give an item id or key")
	}
	for _, get := range []func(context.Context, string) (db.InboxItem, error){q.GetInboxItem, q.GetLiveInboxItemByKey, q.GetLatestInboxItemByKey} {
		r, err := get(ctx, ref)
		if !errors.Is(err, sql.ErrNoRows) {
			return r, err
		}
	}
	return db.InboxItem{}, fmt.Errorf("%w: %q", ErrNotFound, ref)
}

// Get returns an item with its log.
func (s *Store) Get(ctx context.Context, id string) (model.InboxItem, error) {
	it, err := s.item(ctx, s.q, id)
	if err != nil {
		return it, err
	}
	rows, err := s.q.ListInboxItemEvents(ctx, id)
	if err != nil {
		return model.InboxItem{}, err
	}
	for _, r := range rows {
		e, err := decodeEvent(r.Seq, r.ItemID, r.Kind, r.Data, r.CreatedAt)
		if err != nil {
			return model.InboxItem{}, err
		}
		it.Events = append(it.Events, e)
	}
	return it, nil
}

func (s *Store) item(ctx context.Context, q *db.Queries, id string) (model.InboxItem, error) {
	r, err := q.GetInboxItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return model.InboxItem{}, ErrNotFound
	}
	if err != nil {
		return model.InboxItem{}, err
	}
	return decodeItem(r)
}

func decodeItem(r db.InboxItem) (model.InboxItem, error) {
	it := model.InboxItem{
		ID: r.ID, Key: r.Key, Source: r.Source, Title: r.Title, Summary: r.Summary, BodyMD: r.BodyMd, AllowReply: r.AllowReply,
		DoneOnResponse: r.DoneOnResponse, Status: r.Status, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Events: []model.InboxEvent{},
	}
	if err := errors.Join(json.Unmarshal([]byte(r.Links), &it.Links), json.Unmarshal([]byte(r.Actions), &it.Actions)); err != nil {
		return model.InboxItem{}, fmt.Errorf("inbox: item %s: %w", r.ID, err)
	}
	if r.ReplyCommand != "" {
		it.ReplyCommand = &model.InboxReplyCommand{}
		if err := json.Unmarshal([]byte(r.ReplyCommand), it.ReplyCommand); err != nil {
			return model.InboxItem{}, fmt.Errorf("inbox: item %s reply command: %w", r.ID, err)
		}
	}
	return it, nil
}

func decodeEvent(seq int64, itemID, kind, data, createdAt string) (model.InboxEvent, error) {
	var d eventData
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		return model.InboxEvent{}, fmt.Errorf("inbox: event %d: %w", seq, err)
	}
	return model.InboxEvent{
		Seq: seq, ItemID: itemID, Kind: kind, ActionID: d.ActionID, ActionLabel: d.ActionLabel, Text: d.Text, Message: d.Message,
		ExitCode: d.ExitCode, Error: d.Error, CreatedAt: createdAt,
	}, nil
}

// List returns the items, newest post first, without their logs; status and source filter them when set.
func (s *Store) List(ctx context.Context, status, source string) ([]model.InboxItem, error) {
	switch status {
	case "", StatusOpen, StatusActioned, StatusDone:
	default:
		return nil, fmt.Errorf("validation: status %q must be open, actioned or done", status)
	}
	rows, err := s.q.ListInboxItems(ctx)
	if err != nil {
		return nil, err
	}
	out := []model.InboxItem{}
	for _, r := range rows {
		if (status != "" && r.Status != status) || (source != "" && r.Source != source) {
			continue
		}
		it, err := decodeItem(r)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// CountOpen returns how many items wait on the user.
func (s *Store) CountOpen(ctx context.Context) (int, error) {
	n, err := s.q.CountOpenInboxItems(ctx)
	return int(n), err
}

// Events returns the log entries after seq, across items, oldest first.
func (s *Store) Events(ctx context.Context, after int64) ([]model.InboxEvent, error) {
	rows, err := s.q.ListInboxEventsAfter(ctx, after)
	if err != nil {
		return nil, err
	}
	out := make([]model.InboxEvent, 0, len(rows))
	for _, r := range rows {
		e, err := decodeEvent(r.Seq, r.ItemID, r.Kind, r.Data, r.CreatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// Wait returns the log entries after seq after that match (all when match is nil), waiting up to timeout for
// one to arrive, and the last seq it read: entries up to it that didn't match needn't be read again. It returns
// none when the timeout passes first.
func (s *Store) Wait(ctx context.Context, after int64, timeout time.Duration, match func(model.InboxEvent) bool) ([]model.InboxEvent, int64, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		// Watch before reading, so an entry logged between the read and the wait still wakes it.
		woke := s.watch()
		events, err := s.Events(ctx, after)
		if err != nil {
			return nil, after, err
		}
		if len(events) > 0 {
			after = events[len(events)-1].Seq
		}
		if match != nil {
			events = slices.DeleteFunc(events, func(e model.InboxEvent) bool { return !match(e) })
		}
		if len(events) > 0 {
			return events, after, nil
		}
		select {
		case <-woke:
		case <-timer.C:
			return []model.InboxEvent{}, after, nil
		case <-ctx.Done():
			return nil, after, ctx.Err()
		}
	}
}

func (s *Store) watch() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wake
}

func (s *Store) changed(id string) {
	s.mu.Lock()
	close(s.wake)
	s.wake = make(chan struct{})
	s.mu.Unlock()
	if s.OnChange != nil {
		s.OnChange(id)
	}
}

// Follow reports, like its own, the changes other processes sharing the database make: `gitura inbox post`
// from a scheduled script, or an agent's MCP server running while the app was closed. See guide.FollowTables.
func (s *Store) Follow(ctx context.Context, every time.Duration) {
	guide.FollowTables(ctx, every, "inbox", guide.Tables{
		Fingerprint: func(ctx context.Context) (string, string, error) {
			fp, err := s.q.InboxItemFingerprint(ctx)
			return fp.Ids, fp.Updated, err
		},
		UpdatedAfter: s.q.ListInboxItemsUpdatedAfter,
		ChangesAfter: func(ctx context.Context, seq int64) ([]guide.Change, error) {
			rows, err := s.q.ListInboxChangesAfter(ctx, seq)
			out := make([]guide.Change, len(rows))
			for i, r := range rows {
				out[i] = guide.Change{ID: r.ItemID, Seq: r.Seq}
			}
			return out, err
		},
	}, s.changed)
}

// tx runs fn in one transaction; _txlock=immediate makes it take the write lock first, so a script and the app
// posting the same key at once can't both insert it.
func (s *Store) tx(ctx context.Context, fn func(*db.Queries) error) error {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func appendEvent(ctx context.Context, q *db.Queries, id, kind string, d eventData, now string) (int64, error) {
	b, err := json.Marshal(d)
	if err != nil {
		return 0, err
	}
	return q.InsertInboxEvent(ctx, db.InsertInboxEventParams{ItemID: id, Kind: kind, Data: string(b), CreatedAt: now})
}
