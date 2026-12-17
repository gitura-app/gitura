package inbox

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/agentstore"
	imodel "app/internal/model"
	"app/models"
)

// BridgeReplyArg is the post_inbox_item argument `gitura mcp --server` sends in place of a reply_command it
// keeps on its own machine. The server build takes it off the call before the tool sees it (WithReplyHost).
const BridgeReplyArg = "bridge_reply"

// ReplyHost is the bridge that keeps an item's reply command on its machine: the OAuth client it signed in
// as, which alone receives the item's responses, and that client's name, shown to the user.
type ReplyHost struct {
	Client string
	Name   string
}

type replyHostKey struct{}

// WithReplyHost returns ctx for posting an item whose reply command h keeps: Post then queues the item's
// responses for h.Client instead of running anything.
func WithReplyHost(ctx context.Context, h ReplyHost) context.Context {
	return context.WithValue(ctx, replyHostKey{}, h)
}

// Reply is a response waiting for the bridge that keeps its item's reply command.
type Reply struct {
	ID      int64  `json:"id"`
	ItemID  string `json:"item_id"`
	Message string `json:"message"`
	// Started is a reply the bridge started; Stop, one the user wants stopped.
	Started bool `json:"started,omitempty"`
	Stop    bool `json:"stop,omitempty"`
}

// Reply states, in model.InboxItem.ReplyState.
const (
	ReplyQueued   = "queued"
	ReplyRunning  = "running"
	ReplyStopping = "stopping"
)

// ErrNoReply is returned for a reply that is not waiting for the client, or not at all.
var ErrNoReply = errors.New("notfound: no such reply")

func (s *Store) replies() *model.Builder[models.InboxReply] {
	return model.Query[models.InboxReply]().WhereEq("user_id", s.user)
}

// Replies returns client's replies, oldest first: with all, every one it hasn't finished; else the ones it
// has to act on, those not started yet and those the user wants stopped.
func (s *Store) Replies(ctx context.Context, client string, all bool) ([]Reply, error) {
	rows, err := s.replies().WhereEq("client_id", client).
		When(!all, func(q *model.Builder[models.InboxReply]) *model.Builder[models.InboxReply] {
			return q.WhereGroup(func(q *model.Builder[models.InboxReply]) *model.Builder[models.InboxReply] {
				return q.WhereNull("started_at").OrWhere("stopping", "=", true)
			})
		}).
		OrderBy("id").Get(ctx)
	out := make([]Reply, len(rows))
	for i, r := range rows {
		out[i] = Reply{ID: r.ID, ItemID: r.ItemID, Message: r.Message, Started: r.StartedAt != nil, Stop: r.Stopping}
	}
	return out, err
}

// WaitReplies returns the replies client has to act on, waiting up to timeout for one; none when the
// timeout passes first.
func (s *Store) WaitReplies(ctx context.Context, client string, timeout time.Duration) ([]Reply, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		woke := s.watch()
		replies, err := s.Replies(ctx, client, false)
		if err != nil || len(replies) > 0 {
			return replies, err
		}
		select {
		case <-woke:
		case <-timer.C:
			return []Reply{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// FinishReply records how the reply command client ran for reply id ended, as RecordCommand does, and
// takes the reply off client's queue.
func (s *Store) FinishReply(ctx context.Context, client string, id int64, r imodel.RunResult) error {
	var item string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		q := s.replies().WhereEq("client_id", client).WhereEq("id", id)
		reply, err := q.First(ctx)
		if db.IsNotFound(err) {
			return ErrNoReply
		}
		if err != nil {
			return err
		}
		item = reply.ItemID
		if _, err := q.Delete(ctx); err != nil {
			return err
		}
		return s.recordCommand(ctx, item, r)
	})
	if err == nil {
		s.changed(item)
	}
	return err
}

// StartReply marks reply id started, before client runs its command; ErrNoReply when it is not waiting to
// start, as when the user stopped it while it was queued.
func (s *Store) StartReply(ctx context.Context, client string, id int64) error {
	q := s.replies().WhereEq("client_id", client).WhereEq("id", id).WhereNull("started_at")
	reply, err := q.First(ctx)
	if db.IsNotFound(err) {
		return ErrNoReply
	}
	if err != nil {
		return err
	}
	started, err := q.Update(ctx, db.Values{"started_at": agentstore.Stamp(s.now())})
	if err != nil {
		return err
	}
	if started == 0 {
		return ErrNoReply
	}
	s.changed(reply.ItemID)
	return nil
}

// StopReplies stops the item's replies: one not started is taken off the queue and logged as stopped, so it
// never runs; one running is flagged for its bridge to stop.
func (s *Store) StopReplies(ctx context.Context, item string) error {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		rows, err := s.replies().WhereEq("item_id", item).Get(ctx)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return errors.New("notfound: no reply command is waiting or running for this item")
		}
		for _, r := range rows {
			if r.StartedAt != nil {
				if _, err := s.replies().WhereEq("id", r.ID).Update(ctx, db.Values{"stopping": true}); err != nil {
					return err
				}
				continue
			}
			if _, err := s.replies().WhereEq("id", r.ID).Delete(ctx); err != nil {
				return err
			}
			if err := s.recordCommand(ctx, item, imodel.RunResult{ExitCode: -1, Cancelled: true}); err != nil {
				return err
			}
		}
		return s.touch(ctx, item, agentstore.Stamp(s.now()))
	})
	if err == nil {
		s.changed(item)
	}
	return err
}

// replyState fills in where the item's latest reply stands with its bridge.
func (s *Store) replyState(ctx context.Context, it *imodel.InboxItem) error {
	r, err := s.replies().WhereEq("item_id", it.ID).OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case r.StartedAt == nil:
		it.ReplyState = ReplyQueued
	case r.Stopping:
		it.ReplyState = ReplyStopping
	default:
		it.ReplyState = ReplyRunning
	}
	if r.StartedAt != nil {
		it.ReplyStartedAt = agentstore.FormatStamp(*r.StartedAt)
	}
	return nil
}
