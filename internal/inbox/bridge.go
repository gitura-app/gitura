package inbox

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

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
}

// ErrNoReply is returned for a reply that is not waiting for the client, or not at all.
var ErrNoReply = errors.New("notfound: no such reply")

// Replies returns the responses waiting for client, oldest first.
func (s *Store) Replies(ctx context.Context, client string) ([]Reply, error) {
	rows, err := model.Query[models.InboxReply]().WhereEq("user_id", s.user).WhereEq("client_id", client).OrderBy("id").Get(ctx)
	out := make([]Reply, len(rows))
	for i, r := range rows {
		out[i] = Reply{ID: r.ID, ItemID: r.ItemID, Message: r.Message}
	}
	return out, err
}

// WaitReplies returns the responses waiting for client, waiting up to timeout for one; none when the
// timeout passes first.
func (s *Store) WaitReplies(ctx context.Context, client string, timeout time.Duration) ([]Reply, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		woke := s.watch()
		replies, err := s.Replies(ctx, client)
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
		q := model.Query[models.InboxReply]().WhereEq("user_id", s.user).WhereEq("client_id", client).WhereEq("id", id)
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
