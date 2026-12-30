package inbox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/internal/agentstore"
	imodel "app/internal/model"
	"app/models"
)

// maxUnanswered caps an agent's messages on an item in a row: each one notifies the user, so a looping agent
// has to stop until they respond.
const maxUnanswered = 10

// AgentMessage is an agent's turn in an item's conversation, under the item as it was posted.
type AgentMessage struct {
	BodyMD  string `json:"body_md" jsonschema:"markdown: your answer or the revised draft, in full; the user sees it under the earlier messages"`
	Summary string `json:"summary,omitempty" jsonschema:"one line shown under the title in the list; default the first line of body_md"`
	// Actions is nil to keep the item's buttons and empty to remove them, which omitempty would not tell apart.
	Actions []imodel.InboxAction `json:"actions,omitzero" jsonschema:"buttons that replace the item's; omit to keep them, [] to remove them"`
}

func normalizeMessage(m AgentMessage) (AgentMessage, error) {
	m.BodyMD, m.Summary = strings.TrimSpace(m.BodyMD), strings.TrimSpace(m.Summary)
	if m.BodyMD == "" {
		return m, errors.New("validation: body_md is required")
	}
	err := errors.Join(agentstore.CheckLen("body_md", m.BodyMD, maxMarkdown), agentstore.CheckLen("summary", m.Summary, maxLine), checkActions(m.Actions))
	if err != nil {
		return m, err
	}
	if m.Summary == "" {
		m.Summary = firstLine(m.BodyMD)
	}
	defaultStyles(m.Actions)
	return m, nil
}

func firstLine(md string) string {
	plain := strings.NewReplacer("**", "", "`", "")
	for line := range strings.Lines(md) {
		line = strings.TrimSpace(strings.TrimLeft(plain.Replace(line), "#>*- \t"))
		if line == "" {
			continue
		}
		if len(line) > maxLine {
			line = strings.ToValidUTF8(line[:maxLine], "")
		}
		return line
	}
	return ""
}

// AddMessage adds an agent's message to the conversation of the item ref names, by id or by key, and opens the
// item again. An item that is done takes none.
func (s *Store) AddMessage(ctx context.Context, ref string, m AgentMessage) (imodel.InboxItem, error) {
	m, err := normalizeMessage(m)
	if err == nil {
		err = s.Limits.CheckBytes("body_md", len(m.BodyMD))
	}
	if err != nil {
		return imodel.InboxItem{}, err
	}
	var id string
	err = db.Transaction(ctx, func(ctx context.Context) error {
		r, err := s.lookup(ctx, strings.TrimSpace(ref))
		if err == nil {
			r, err = s.lockedRow(ctx, r.ID)
		}
		if err != nil {
			return err
		}
		if r.Status == StatusDone {
			return errors.New("validation: this item is done; post a new one instead")
		}
		id = r.ID
		if err := s.checkUnanswered(ctx, id); err != nil {
			return err
		}
		return s.addMessage(ctx, id, m, agentstore.Stamp(s.now()))
	})
	if err != nil {
		return imodel.InboxItem{}, err
	}
	s.changed(id)
	it, err := s.Get(ctx, id)
	if err == nil {
		s.noticeNew(it)
	}
	return it, err
}

func (s *Store) checkUnanswered(ctx context.Context, id string) error {
	response, err := s.events().WhereEq("item_id", id).WhereEq("kind", KindResponse).OrderByDesc("id").First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	n, err := s.events().WhereEq("item_id", id).WhereEq("kind", KindMessage).WhereGt("id", response.ID).Count(ctx)
	if err == nil && n >= maxUnanswered {
		err = fmt.Errorf("validation: you sent %d messages since the user's last response; wait for the next one", n)
	}
	return err
}

func (s *Store) addMessage(ctx context.Context, id string, m AgentMessage, now time.Time) error {
	if _, err := s.appendEvent(ctx, id, KindMessage, models.InboxDetail{Text: m.BodyMD}, now); err != nil {
		return err
	}
	content := db.Values{"summary": m.Summary, "status": StatusOpen, "created_at": now, "updated_at": now}
	if m.Actions != nil {
		content["actions"] = db.JSON[[]imodel.InboxAction]{V: m.Actions}
	}
	_, err := s.items().WhereEq("id", id).Update(ctx, content)
	return err
}

// agentSpokeLast reports whether the agent messaged or re-posted the item after the user's latest response, so
// the item waits on the user again. The read locks because FinishReply reads its queue before it locks the item, and
// MySQL would answer a plain read from that older snapshot, without a message sent in between.
func (s *Store) agentSpokeLast(ctx context.Context, id string) (bool, error) {
	e, err := s.events().WhereEq("item_id", id).WhereIn("kind", []string{KindResponse, KindMessage, KindReposted}).OrderByDesc("id").LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	return e.Kind != KindResponse, err
}
