// Package inbox keeps the decisions agents and scripts ask the user for: the store with its event log, the
// MCP tools, the `gitura inbox` command line, and running an item's reply command.
package inbox

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/guide"
	"app/internal/logger"
	imodel "app/internal/model"
	"app/models"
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

// timeLayout has a fixed width so timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// maxErrorBytes caps the tail of a failed reply command's stderr kept in its event, and maxOutputBytes the
// tail of the stdout kept from a command that ran on an agent's machine.
const (
	maxErrorBytes  = 2000
	maxOutputBytes = 4000
)

// ErrNotFound is returned for an item that does not exist.
var ErrNotFound = errors.New("notfound: no such inbox item")

// Store keeps one user's inbox items and wakes waiters when their log grows. Its methods take a context
// carrying the Laravel application (see laravel.App.Context).
type Store struct {
	user int64
	now  func() time.Time

	mu   sync.Mutex
	wake chan struct{}
	// OnChange, when set, is called after every change to an item, outside any lock; "" is items being added.
	OnChange func(itemID string)
	// Limits caps the items not done and the size of an item's body.
	Limits guide.Limits
	// OnNotice, when set, is called for each item posted, outside any lock.
	OnNotice func(imodel.Notice)
	// following is set by Follow, whose poll then reports every post, this process's too.
	following atomic.Bool
}

// NewStore returns the inbox store of the user with ID user.
func NewStore(user int64) *Store {
	return &Store{user: user, now: time.Now, wake: make(chan struct{})}
}

func (s *Store) stamp() time.Time {
	return s.now().UTC().Truncate(time.Millisecond)
}

func (s *Store) items() *model.Builder[models.InboxItem] {
	return model.Query[models.InboxItem]().WhereEq("user_id", s.user)
}

func (s *Store) events() *model.Builder[models.InboxEvent] {
	return model.Query[models.InboxEvent]().WhereEq("user_id", s.user)
}

// Post adds an item, or, when its key names an item that is not done, replaces that item's content and
// opens it again. It returns the item and the seq of the event it logged.
func (s *Store) Post(ctx context.Context, p imodel.InboxPost) (imodel.InboxItem, int64, error) {
	p, err := normalize(p)
	if err == nil {
		err = s.Limits.CheckBytes("body_md", len(p.BodyMD))
	}
	if _, bridged := ctx.Value(replyHostKey{}).(ReplyHost); err == nil && bridged && p.ReplyCommand != nil {
		err = errors.New("validation: give reply_command or bridge_reply, not both")
	}
	if err != nil {
		return imodel.InboxItem{}, 0, err
	}
	var id string
	var seq int64
	created := false
	err = db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		id, seq, created, err = s.upsert(ctx, p)
		return err
	})
	if err != nil {
		return imodel.InboxItem{}, 0, err
	}
	if created {
		s.changed("")
	}
	s.changed(id)
	it, err := s.Get(ctx, id)
	if err == nil && created {
		s.noticeNew(it)
	}
	return it, seq, err
}

// noticeNew reports a new item this store posted, unless Follow's poll will.
func (s *Store) noticeNew(it imodel.InboxItem) {
	if !s.following.Load() {
		s.notice(it)
	}
}

func (s *Store) notice(it imodel.InboxItem) {
	if s.OnNotice != nil {
		s.OnNotice(imodel.Notice{Kind: imodel.NoticeInbox, Title: it.Title, Body: cmp.Or(it.Summary, it.Source), ID: it.ID})
	}
}

// startup is where the inbox log stood when Follow began: posts up to it are old news.
type startup struct {
	// seq is the log's last event then, when it could be read; known says whether it was.
	seq   int64
	known bool
	// at is when following began, the boundary when seq is unknown.
	at time.Time
}

func (b startup) before(r models.InboxEvent) bool {
	if b.known {
		return r.ID <= b.seq
	}
	return r.CreatedAt.Before(b.at)
}

// startupOf reads where the log stands now; a failed read leaves the time as the boundary.
func (s *Store) startupOf(ctx context.Context) startup {
	b := startup{at: s.stamp()}
	last, err := s.events().Max[*int64](ctx, "id")
	if err != nil {
		logger.L.Warn("inbox: can't read the event log; posts made in the same millisecond as startup may notify", "err", err)
		return b
	}
	b.known = true
	if last != nil {
		b.seq = *last
	}
	return b
}

// noticePosted reports the items rows posted after b; a following store learns of posts only through here.
func (s *Store) noticePosted(ctx context.Context, rows []models.InboxEvent, b startup) {
	for _, r := range rows {
		if r.Kind != KindPosted || s.OnNotice == nil || b.before(r) {
			continue
		}
		it, err := s.item(ctx, r.ItemID)
		if err != nil {
			logger.L.Warn("inbox: no notification for a posted item", "item", r.ItemID, "err", err)
			continue
		}
		s.notice(it)
	}
}

// upsert replaces the content of the item p's key names when it is not done, else inserts a new item, and logs
// which it did. It returns the item's id, the event's seq and whether the item is new.
func (s *Store) upsert(ctx context.Context, p imodel.InboxPost) (string, int64, bool, error) {
	now := s.stamp()
	host, _ := ctx.Value(replyHostKey{}).(ReplyHost)
	content := db.Values{
		"source": p.Source, "title": p.Title, "summary": p.Summary, "body_md": p.BodyMD,
		"links": db.JSON[[]imodel.InboxLink]{V: p.Links}, "actions": db.JSON[[]imodel.InboxAction]{V: p.Actions},
		"allow_reply": *p.AllowReply, "done_on_response": p.DoneOnResponse,
		"status": StatusOpen, "created_at": now, "updated_at": now, "reply_command": nil,
		"reply_client": host.Client, "reply_host": host.Name,
	}
	if c := replyCommand(p.ReplyCommand); c != nil {
		content["reply_command"] = c
	}
	if p.Key != "" {
		live, err := s.live(ctx, p.Key)
		if err == nil {
			if _, err := s.items().WhereEq("id", live.ID).Update(ctx, content); err != nil {
				return "", 0, false, err
			}
			seq, err := s.appendEvent(ctx, live.ID, KindReposted, models.InboxDetail{}, now)
			return live.ID, seq, false, err
		}
		if !db.IsNotFound(err) {
			return "", 0, false, err
		}
	}
	open, err := s.items().WhereNe("status", StatusDone).Count(ctx)
	if err != nil {
		return "", 0, false, err
	}
	if err := s.Limits.CheckOpen(open, "inbox items that aren't done", "Close or dismiss some first."); err != nil {
		return "", 0, false, err
	}
	it := models.InboxItem{
		UserID: s.user, Key: p.Key, Source: p.Source, Title: p.Title, Summary: p.Summary, BodyMD: p.BodyMD,
		Links: db.JSON[[]imodel.InboxLink]{V: p.Links}, Actions: db.JSON[[]imodel.InboxAction]{V: p.Actions},
		AllowReply: *p.AllowReply, ReplyCommand: replyCommand(p.ReplyCommand), DoneOnResponse: p.DoneOnResponse,
		ReplyClient: host.Client, ReplyHost: host.Name, Status: StatusOpen, CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &it); err != nil {
		return "", 0, false, err
	}
	seq, err := s.appendEvent(ctx, it.ID, KindPosted, models.InboxDetail{}, now)
	return it.ID, seq, true, err
}

func replyCommand(c *imodel.InboxReplyCommand) *db.JSON[imodel.InboxReplyCommand] {
	if c == nil {
		return nil
	}
	return &db.JSON[imodel.InboxReplyCommand]{V: *c}
}

// live returns the item key names that is not done.
func (s *Store) live(ctx context.Context, key string) (models.InboxItem, error) {
	return s.items().WhereEq("key", key).WhereNe("status", StatusDone).First(ctx)
}

// Response is what the user sent on an item: the event logged and the message for the agent. Command is
// the reply command to run with Message here, nil when agents pull responses or a bridge runs it.
type Response struct {
	Item    imodel.InboxItem
	Seq     int64
	Message string
	Command *imodel.InboxReplyCommand
}

// Respond logs the user's response to an item that is not done: an action, free text, or both. Without a
// reply command the response has reached the agent once logged, so the item moves to actioned, or done when
// it was posted with done_on_response; with one, RecordCommand moves it once the command succeeds. A bridge's
// reply command gets the response queued for the bridge, which reports through FinishReply.
func (s *Store) Respond(ctx context.Context, id, actionID, text string) (Response, error) {
	text = strings.TrimSpace(text)
	if err := guide.CheckLen("reply", text, maxMarkdown); err != nil {
		return Response{}, err
	}
	var out Response
	err := db.Transaction(ctx, func(ctx context.Context) error {
		row, err := s.lockedRow(ctx, id)
		if err != nil {
			return err
		}
		it := toItem(row)
		action, err := checkResponse(it, actionID, text)
		if err != nil {
			return err
		}
		out.Message = Message(it, action, text)
		d := models.InboxDetail{Text: text, Message: out.Message}
		if action != nil {
			d.ActionID, d.ActionLabel = action.ID, action.Label
		}
		now := s.stamp()
		if out.Seq, err = s.appendEvent(ctx, id, KindResponse, d, now); err != nil {
			return err
		}
		out.Command = it.ReplyCommand
		if row.ReplyClient != "" {
			if err := model.Create(ctx, &models.InboxReply{UserID: s.user, ItemID: id, ClientID: row.ReplyClient, Message: out.Message, CreatedAt: now}); err != nil {
				return err
			}
			return s.touch(ctx, id, now)
		}
		if it.ReplyCommand != nil {
			return s.touch(ctx, id, now)
		}
		return s.setStatus(ctx, id, reached(it), now)
	})
	if err != nil {
		return Response{}, err
	}
	s.changed(id)
	out.Item, err = s.Get(ctx, id)
	return out, err
}

func checkResponse(it imodel.InboxItem, actionID, text string) (*imodel.InboxAction, error) {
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
	i := slices.IndexFunc(it.Actions, func(a imodel.InboxAction) bool { return a.ID == actionID })
	if i < 0 {
		return nil, fmt.Errorf("validation: the item has no action %q", actionID)
	}
	return &it.Actions[i], nil
}

// reached is the status an item moves to once a response reaches its agent.
func reached(it imodel.InboxItem) string {
	if it.DoneOnResponse {
		return StatusDone
	}
	return StatusActioned
}

// RecordCommand logs how an item's reply command ended. Success moves the item to actioned, or done when
// it was posted with done_on_response; a failure leaves it as it was, with the error in its log.
func (s *Store) RecordCommand(ctx context.Context, id string, r imodel.RunResult) error {
	err := db.Transaction(ctx, func(ctx context.Context) error { return s.recordCommand(ctx, id, r) })
	if err == nil {
		s.changed(id)
	}
	return err
}

func (s *Store) recordCommand(ctx context.Context, id string, r imodel.RunResult) error {
	row, err := s.lockedRow(ctx, id)
	if err != nil {
		return err
	}
	d := models.InboxDetail{ExitCode: r.ExitCode}
	failed := r.ExitCode != 0 || r.Cancelled
	if failed {
		d.Error = commandError(r)
	}
	if row.ReplyHost != "" {
		d.Output = tail(strings.TrimSpace(r.Stdout), maxOutputBytes)
	}
	now := s.stamp()
	if _, err := s.appendEvent(ctx, id, KindCommand, d, now); err != nil {
		return err
	}
	if failed || row.Status == StatusDone {
		return s.touch(ctx, id, now)
	}
	return s.setStatus(ctx, id, reached(toItem(row)), now)
}

// tail is the last limit bytes of s, marked as cut when it is longer.
func tail(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return "…" + s[len(s)-limit:]
}

// commandError is why a reply command failed, from the end of its stderr.
func commandError(r imodel.RunResult) string {
	if r.Cancelled {
		return "The command was stopped."
	}
	msg := tail(strings.TrimSpace(r.Stderr), maxErrorBytes)
	if msg == "" {
		msg = fmt.Sprintf("The command exited with code %d.", r.ExitCode)
	}
	return msg
}

// Close marks the item ref names, by id or by key, done with note in its log. An item already done is
// returned as it is; a key names its item that is not done, else its latest one.
func (s *Store) Close(ctx context.Context, ref, note string) (imodel.InboxItem, error) {
	ref, note = strings.TrimSpace(ref), strings.TrimSpace(note)
	if err := guide.CheckLen("note", note, maxMarkdown); err != nil {
		return imodel.InboxItem{}, err
	}
	var id string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		r, err := s.lookup(ctx, ref)
		if err == nil {
			r, err = s.lockedRow(ctx, r.ID)
		}
		id = r.ID
		if err != nil || r.Status == StatusDone {
			return err
		}
		return s.finish(ctx, id, KindClosed, note)
	})
	if err != nil {
		return imodel.InboxItem{}, err
	}
	s.changed(id)
	return s.Get(ctx, id)
}

// Dismiss marks an item done without running its reply command; agents waiting on the log see a dismissed event.
// An item already done is left alone.
func (s *Store) Dismiss(ctx context.Context, id string) error {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		r, err := s.lockedRow(ctx, id)
		if err != nil || r.Status == StatusDone {
			return err
		}
		return s.finish(ctx, id, KindDismissed, "")
	})
	if err == nil {
		s.changed(id)
	}
	return err
}

func (s *Store) finish(ctx context.Context, id, kind, note string) error {
	now := s.stamp()
	if _, err := s.appendEvent(ctx, id, kind, models.InboxDetail{Text: note}, now); err != nil {
		return err
	}
	return s.setStatus(ctx, id, StatusDone, now)
}

func (s *Store) setStatus(ctx context.Context, id, status string, now time.Time) error {
	_, err := s.items().WhereEq("id", id).Update(ctx, db.Values{"status": status, "updated_at": now})
	return err
}

func (s *Store) touch(ctx context.Context, id string, now time.Time) error {
	_, err := s.items().WhereEq("id", id).Update(ctx, db.Values{"updated_at": now})
	return err
}

// lookup finds an item by id, else by key: the one that is not done, else the latest.
func (s *Store) lookup(ctx context.Context, ref string) (models.InboxItem, error) {
	if ref == "" {
		return models.InboxItem{}, errors.New("validation: give an item id or key")
	}
	byKey := s.items().WhereEq("key", ref).WhereNe("key", "")
	for _, q := range []*model.Builder[models.InboxItem]{
		s.items().WhereEq("id", ref),
		byKey.WhereNe("status", StatusDone),
		byKey.OrderByDesc("updated_at"),
	} {
		r, err := q.First(ctx)
		if !db.IsNotFound(err) {
			return r, err
		}
	}
	return models.InboxItem{}, fmt.Errorf("%w: %q", ErrNotFound, ref)
}

// Get returns an item with its log.
func (s *Store) Get(ctx context.Context, id string) (imodel.InboxItem, error) {
	it, err := s.item(ctx, id)
	if err != nil {
		return it, err
	}
	if it.ReplyHost != "" {
		if err := s.replyState(ctx, &it); err != nil {
			return imodel.InboxItem{}, err
		}
	}
	rows, err := s.events().WhereEq("item_id", id).OrderBy("id").Get(ctx)
	if err != nil {
		return imodel.InboxItem{}, err
	}
	for _, r := range rows {
		it.Events = append(it.Events, toEvent(r))
	}
	return it, nil
}

func (s *Store) item(ctx context.Context, id string) (imodel.InboxItem, error) {
	r, err := s.row(ctx, id)
	if err != nil {
		return imodel.InboxItem{}, err
	}
	return toItem(r), nil
}

func (s *Store) row(ctx context.Context, id string) (models.InboxItem, error) {
	r, err := s.items().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return r, ErrNotFound
	}
	return r, err
}

// lockedRow is row, also taking the item's row lock for the rest of the transaction.
// Write transactions take it first: a write logs an event and then updates the row, and on MySQL the event's
// foreign-key check takes a shared lock on the row, which two writers deadlock upgrading.
func (s *Store) lockedRow(ctx context.Context, id string) (models.InboxItem, error) {
	r, err := s.items().WhereEq("id", id).LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return r, ErrNotFound
	}
	return r, err
}

func toItem(r models.InboxItem) imodel.InboxItem {
	it := imodel.InboxItem{
		ID: r.ID, Key: r.Key, Source: r.Source, Title: r.Title, Summary: r.Summary, BodyMD: r.BodyMD,
		Links: r.Links.V, Actions: r.Actions.V, AllowReply: r.AllowReply, DoneOnResponse: r.DoneOnResponse, ReplyHost: r.ReplyHost,
		Status: r.Status, CreatedAt: r.CreatedAt.UTC().Format(timeLayout), UpdatedAt: r.UpdatedAt.UTC().Format(timeLayout),
		Events: []imodel.InboxEvent{},
	}
	if it.Links == nil {
		it.Links = []imodel.InboxLink{}
	}
	if it.Actions == nil {
		it.Actions = []imodel.InboxAction{}
	}
	if r.ReplyCommand != nil {
		c := r.ReplyCommand.V
		it.ReplyCommand = &c
	}
	return it
}

func toEvent(r models.InboxEvent) imodel.InboxEvent {
	d := r.Data.V
	return imodel.InboxEvent{
		Seq: r.ID, ItemID: r.ItemID, Kind: r.Kind, ActionID: d.ActionID, ActionLabel: d.ActionLabel, Text: d.Text,
		Message: d.Message, ExitCode: d.ExitCode, Error: d.Error, Output: d.Output, CreatedAt: r.CreatedAt.UTC().Format(timeLayout),
	}
}

// List returns the items, newest post first, without their logs; status and source filter them when set.
func (s *Store) List(ctx context.Context, status, source string) ([]imodel.InboxItem, error) {
	switch status {
	case "", StatusOpen, StatusActioned, StatusDone:
	default:
		return nil, fmt.Errorf("validation: status %q must be open, actioned or done", status)
	}
	rows, err := s.items().
		When(status != "", func(q *model.Builder[models.InboxItem]) *model.Builder[models.InboxItem] {
			return q.WhereEq("status", status)
		}).
		When(source != "", func(q *model.Builder[models.InboxItem]) *model.Builder[models.InboxItem] {
			return q.WhereEq("source", source)
		}).
		OrderByDesc("created_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]imodel.InboxItem, len(rows))
	for i, r := range rows {
		out[i] = toItem(r)
	}
	return out, nil
}

// CountOpen returns how many items wait on the user.
func (s *Store) CountOpen(ctx context.Context) (int, error) {
	n, err := s.items().WhereEq("status", StatusOpen).Count(ctx)
	return int(n), err
}

// Events returns the log entries after seq, across items, oldest first.
func (s *Store) Events(ctx context.Context, after int64) ([]imodel.InboxEvent, error) {
	rows, err := s.events().WhereGt("id", after).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]imodel.InboxEvent, len(rows))
	for i, r := range rows {
		out[i] = toEvent(r)
	}
	return out, nil
}

// Wait returns the log entries after seq after that match (all when match is nil), waiting up to timeout for
// one to arrive, and the last seq it read: entries up to it that didn't match needn't be read again. It returns
// none when the timeout passes first.
func (s *Store) Wait(ctx context.Context, after int64, timeout time.Duration, match func(imodel.InboxEvent) bool) ([]imodel.InboxEvent, int64, error) {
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
			events = slices.DeleteFunc(events, func(e imodel.InboxEvent) bool { return !match(e) })
		}
		if len(events) > 0 {
			return events, after, nil
		}
		select {
		case <-woke:
		case <-timer.C:
			return []imodel.InboxEvent{}, after, nil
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
	s.following.Store(true)
	// Posts from before following are old news, even when the first reads fail and a later one finds them.
	since := s.startupOf(ctx)
	guide.FollowTables(ctx, every, "inbox", guide.Tables{
		Fingerprint: func(ctx context.Context) (string, string, error) {
			ids, err := s.items().OrderBy("id").Pluck[string](ctx, "id")
			if err != nil {
				return "", "", err
			}
			latest, err := s.items().Max[*time.Time](ctx, "updated_at")
			if err != nil || latest == nil {
				return strings.Join(ids, ","), "", err
			}
			return strings.Join(ids, ","), latest.UTC().Format(timeLayout), nil
		},
		UpdatedAfter: func(ctx context.Context, after string) ([]string, error) {
			t, err := parseStamp(after)
			if err != nil {
				return nil, err
			}
			return s.items().WhereGt("updated_at", t).Pluck[string](ctx, "id")
		},
		ChangesAfter: func(ctx context.Context, seq int64) ([]guide.Change, error) {
			rows, err := s.events().WhereGt("id", seq).OrderBy("id").Get(ctx)
			if err == nil {
				s.noticePosted(ctx, rows, since)
			}
			out := make([]guide.Change, len(rows))
			for i, r := range rows {
				out[i] = guide.Change{ID: r.ItemID, Seq: r.ID}
			}
			return out, err
		},
	}, s.changed)
}

func parseStamp(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(timeLayout, s)
}

func (s *Store) appendEvent(ctx context.Context, id, kind string, d models.InboxDetail, now time.Time) (int64, error) {
	e := models.InboxEvent{UserID: s.user, ItemID: id, Kind: kind, Data: db.JSON[models.InboxDetail]{V: d}, CreatedAt: now}
	if err := model.Create(ctx, &e); err != nil {
		return 0, err
	}
	return e.ID, nil
}
