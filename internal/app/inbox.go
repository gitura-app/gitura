package app

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"app/internal/inbox"
	"app/internal/logger"
	"app/internal/model"
	"app/internal/runner"
)

// inboxStore returns the inbox store, or a "db:" error when the state database is unavailable.
func (a *App) inboxStore() (*inbox.Store, error) {
	if a.inbox == nil {
		return nil, fmt.Errorf("db: state database is not available")
	}
	return a.inbox, nil
}

// ListInboxItems returns every inbox item, newest post first, without their logs.
//
// Error prefix: "db:".
func (a *App) ListInboxItems() ([]model.InboxItem, error) {
	s, err := a.inboxStore()
	if err != nil {
		return nil, err
	}
	return s.List(a.ctx, inbox.ListFilter{})
}

// GetInboxItem returns an inbox item with its log.
//
// Error prefixes: "db:", "notfound:".
func (a *App) GetInboxItem(id string) (model.InboxItem, error) {
	s, err := a.inboxStore()
	if err != nil {
		return model.InboxItem{}, err
	}
	return s.Get(a.ctx, id)
}

// CountOpenInboxItems returns how many inbox items wait on the user, for the rail's badge.
//
// Error prefix: "db:".
func (a *App) CountOpenInboxItems() (int, error) {
	s, err := a.inboxStore()
	if err != nil {
		return 0, err
	}
	return s.CountOpen(a.ctx)
}

// RespondInboxItem sends the user's response to an item's agent: the action actionID, the free text, or
// both. When the item has a reply command, it starts with the response on stdin and reports through the
// "command:run:*" events like other runs; the item moves on once it exits 0.
//
// Error prefixes: "db:", "notfound:", "validation:".
func (a *App) RespondInboxItem(id, actionID, text string) (model.InboxItem, error) {
	s, err := a.inboxStore()
	if err != nil {
		return model.InboxItem{}, err
	}
	r, err := s.Respond(a.ctx, id, actionID, text)
	if err != nil {
		return model.InboxItem{}, err
	}
	if r.Command != nil {
		a.runReply(s, r)
	}
	return r.Item, nil
}

// runReply runs a response's reply command in the background, as a run the user sees and can stop.
func (a *App) runReply(s *inbox.Store, r inbox.Response) {
	runID := uuid.NewString()
	ctx, cancel := context.WithCancel(context.Background())
	a.runCancelsMu.Lock()
	a.runCancels[runID] = cancel
	a.runCancelsMu.Unlock()

	name := "Inbox: " + r.Item.Title
	a.emit("command:run:pending", model.RunResult{
		RunID: runID, CommandName: name, Input: r.Message, StartedAt: time.Now().UTC().Format(time.RFC3339), Running: true,
	})
	go func() {
		defer func() {
			a.runCancelsMu.Lock()
			delete(a.runCancels, runID)
			a.runCancelsMu.Unlock()
			cancel()
		}()
		result := runner.RunArgv(ctx, name, r.Command.Argv, r.Command.Cwd, r.Message, func(stream, chunk string) {
			a.emit("command:run:output", model.RunOutput{RunID: runID, Stream: stream, Chunk: chunk})
		})
		result.RunID = runID
		// The run ends here even when recording it fails, so the run panel never spins forever.
		a.emit("command:run:complete", result)
		a.runNotice(result)
		if err := s.RecordCommand(context.WithoutCancel(a.ctx), r.Item.ID, result); err != nil {
			logger.L.Warn("inbox: could not record the reply command's result", "item", r.Item.ID, "err", err)
		}
		logger.L.Info("inbox reply command finished", "item", r.Item.ID, "exit_code", result.ExitCode, "cancelled", result.Cancelled)
	}()
}

// DismissInboxItem marks an item done without sending its agent anything.
//
// Error prefixes: "db:", "notfound:".
func (a *App) DismissInboxItem(id string) error {
	s, err := a.inboxStore()
	if err != nil {
		return err
	}
	return s.Dismiss(a.ctx, id)
}

// StopInboxReply stops the reply command an agent's machine runs for the item through its bridge: one
// queued never runs, and one running is stopped when the bridge next checks in.
//
// Error prefixes: "db:", "notfound:".
func (a *App) StopInboxReply(id string) error {
	s, err := a.inboxStore()
	if err != nil {
		return err
	}
	return s.StopReplies(a.ctx, id)
}
