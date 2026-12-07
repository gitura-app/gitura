package grill

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"gitura/internal/db"
	"gitura/internal/guide"
	"gitura/internal/model"
)

// Event kinds in a grill's log.
const (
	// KindSend is the user sending actions; agents wait on these.
	KindSend = "send"
	// KindMessage is a discussion message on a question, or on the visual when its thread is "".
	KindMessage = "message"
)

// timeLayout has a fixed width so stored timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// listenGrace is how long an agent counts as listening after a wait returns, for it to call the next one.
const listenGrace = 15 * time.Second

// ErrNotFound is returned for a grill or question that does not exist.
var ErrNotFound = errors.New("notfound: no such design grill or question")

// Send is one batch of actions the user sent to the agent.
type Send struct {
	Seq       int64               `json:"seq"`
	CreatedAt string              `json:"created_at"`
	Actions   []model.GrillAction `json:"actions"`
	// Subagent is the user's Use subagent choice when sending: draw and research in a subagent.
	Subagent bool `json:"subagent"`
}

type sendData struct {
	Actions  []model.GrillAction `json:"actions"`
	Subagent bool                `json:"subagent"`
}

type messageData struct {
	Author string `json:"author"`
	Body   string `json:"body"`
}

// visualMeta is what the grill_session.visual column holds; the HTML has its own column.
type visualMeta struct {
	Kind      string `json:"kind"`
	Version   int    `json:"version"`
	Note      string `json:"note"`
	OutOfDate bool   `json:"out_of_date"`
	Drawing   bool   `json:"drawing"`
}

// Store keeps design grills in the app's SQLite database and wakes waiters when one changes.
type Store struct {
	sql *sql.DB
	q   *db.Queries
	now func() time.Time

	mu       sync.Mutex
	watchers map[string]chan struct{}
	// OnChange, when set, is called after every change to a grill, outside any lock; "" is the list changing.
	OnChange func(sessionID string)
}

// NewStore returns a Store over sqlDB, which must have the schema applied (see db.Open).
func NewStore(sqlDB *sql.DB) *Store {
	return &Store{sql: sqlDB, q: db.New(sqlDB), now: time.Now, watchers: map[string]chan struct{}{}}
}

func (s *Store) stamp() string {
	return s.now().UTC().Format(timeLayout)
}

// Start is what an agent starts a grill with.
type Start struct {
	Topic     string
	Intent    string
	Doc       string
	Project   string
	Axes      []model.GrillAxis
	Terms     []model.GrillTerm
	Questions []model.GrillQuestionSpec
	Note      string
}

// Create stores a new grill with its first round of questions.
func (s *Store) Create(ctx context.Context, in Start) (model.GrillSession, error) {
	in.Topic, in.Intent = strings.TrimSpace(in.Topic), strings.TrimSpace(in.Intent)
	if in.Topic == "" {
		return model.GrillSession{}, errors.New("validation: topic is required")
	}
	if err := errors.Join(checkLen("topic", in.Topic, maxTitle), checkLen("intent", in.Intent, maxText)); err != nil {
		return model.GrillSession{}, err
	}
	doc, err := docPath(in.Project, in.Doc)
	if err != nil {
		return model.GrillSession{}, err
	}
	axes, err := normalizeAxes(in.Axes)
	if err != nil {
		return model.GrillSession{}, err
	}
	axesJSON, err := json.Marshal(axes)
	if err != nil {
		return model.GrillSession{}, err
	}
	id := uuid.NewString()
	now := s.stamp()
	err = s.tx(ctx, id, true, func(q *db.Queries) error {
		if err := q.InsertGrillSession(ctx, db.InsertGrillSessionParams{
			ID: id, Topic: in.Topic, Intent: in.Intent, Doc: doc, Project: in.Project, Axes: string(axesJSON), CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		return s.update(ctx, q, id, Update{Questions: in.Questions, Terms: in.Terms, Note: &in.Note})
	})
	if err != nil {
		return model.GrillSession{}, err
	}
	return s.Get(ctx, id)
}

// docPath returns doc relative to project, which must be absolute; doc defaults to docs/design.md and may
// be absolute when it lies inside project.
func docPath(project, doc string) (string, error) {
	if !filepath.IsAbs(project) {
		return "", fmt.Errorf("validation: project %q must be an absolute path", project)
	}
	if err := errors.Join(checkLen("project", project, maxText), checkLen("doc", doc, maxText)); err != nil {
		return "", err
	}
	if strings.TrimSpace(doc) == "" {
		doc = filepath.Join("docs", "design.md")
	}
	if filepath.IsAbs(doc) {
		rel, err := filepath.Rel(project, doc)
		if err != nil {
			return "", fmt.Errorf("validation: doc %q: %w", doc, err)
		}
		doc = rel
	}
	doc = filepath.Clean(doc)
	if !filepath.IsLocal(doc) {
		return "", fmt.Errorf("validation: doc %q must lie inside the project", doc)
	}
	return filepath.ToSlash(doc), nil
}

// DocPath returns the absolute path of a grill's design doc.
func (s *Store) DocPath(ctx context.Context, id string) (string, error) {
	r, err := s.row(ctx, s.q, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(r.Project, filepath.FromSlash(r.Doc)), nil
}

func (s *Store) row(ctx context.Context, q *db.Queries, id string) (db.GrillSession, error) {
	r, err := q.GetGrillSession(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// Get returns a grill with its questions, discussions, visual and what waits to be sent.
func (s *Store) Get(ctx context.Context, id string) (model.GrillSession, error) {
	// One read transaction, so last_seq never runs ahead of the rows it is read with. A plain BEGIN on its
	// own connection: BeginTx takes the write lock (the DSN's _txlock=immediate), which a read needn't wait on.
	conn, err := s.sql.Conn(ctx)
	if err != nil {
		return model.GrillSession{}, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return model.GrillSession{}, err
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") }()
	return s.get(ctx, db.New(conn), id)
}

func (s *Store) get(ctx context.Context, q *db.Queries, id string) (model.GrillSession, error) {
	r, err := s.row(ctx, q, id)
	if err != nil {
		return model.GrillSession{}, err
	}
	out := model.GrillSession{
		ID: r.ID, Topic: r.Topic, Intent: r.Intent, Doc: r.Doc, Project: r.Project, Status: r.Status, Note: r.Note,
		UseSubagent: r.UseSubagent, ListenUntil: r.ListenUntil, HandledSeq: r.HandledSeq, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Pending: []model.GrillAction{},
	}
	if err := decodeSession(r, &out); err != nil {
		return model.GrillSession{}, err
	}
	if out.Questions, err = questions(ctx, q, id); err != nil {
		return model.GrillSession{}, err
	}
	rows, err := q.ListGrillEvents(ctx, db.ListGrillEventsParams{SessionID: id, Seq: 0})
	if err != nil {
		return model.GrillSession{}, err
	}
	for _, e := range rows {
		out.LastSeq = e.Seq
		if err := addEvent(&out, e, r.HandledSeq); err != nil {
			return model.GrillSession{}, err
		}
	}
	return out, nil
}

func decodeSession(r db.GrillSession, out *model.GrillSession) error {
	var meta visualMeta
	if r.Visual != "" {
		if err := json.Unmarshal([]byte(r.Visual), &meta); err != nil {
			return fmt.Errorf("grill: visual: %w", err)
		}
	}
	out.Visual = model.GrillVisual{
		Kind: meta.Kind, Version: meta.Version, Note: meta.Note, HTML: r.VisualHtml, OutOfDate: meta.OutOfDate, Drawing: meta.Drawing,
		Messages: []model.GrillMessage{},
	}
	for _, f := range []struct {
		data string
		into any
	}{{r.Axes, &out.Axes}, {r.Terms, &out.Terms}, {r.Staged, &out.Staged}} {
		if err := json.Unmarshal([]byte(f.data), f.into); err != nil {
			return fmt.Errorf("grill: %w", err)
		}
	}
	return nil
}

// addEvent adds e to the grill it belongs to: a message to its thread, a send not yet handled to Pending.
func addEvent(out *model.GrillSession, e db.ListGrillEventsRow, handled int64) error {
	switch e.Kind {
	case KindMessage:
		var m messageData
		if err := json.Unmarshal([]byte(e.Data), &m); err != nil {
			return err
		}
		msg := model.GrillMessage{Seq: e.Seq, Author: m.Author, Body: m.Body, CreatedAt: e.CreatedAt}
		if e.Thread == "" {
			out.Visual.Messages = append(out.Visual.Messages, msg)
			return nil
		}
		if i := slices.IndexFunc(out.Questions, func(q model.GrillQuestion) bool { return q.ID == e.Thread }); i >= 0 {
			out.Questions[i].Messages = append(out.Questions[i].Messages, msg)
		}
	case KindSend:
		if e.Seq <= handled {
			return nil
		}
		var d sendData
		if err := json.Unmarshal([]byte(e.Data), &d); err != nil {
			return err
		}
		if !out.Working {
			out.Working, out.WorkingSince = true, e.CreatedAt
		}
		out.Pending = append(out.Pending, d.Actions...)
	}
	return nil
}

func questions(ctx context.Context, q *db.Queries, id string) ([]model.GrillQuestion, error) {
	rows, err := q.ListGrillQuestions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]model.GrillQuestion, len(rows))
	for i, r := range rows {
		gq := model.GrillQuestion{Status: r.Status, Updated: r.Updated, Exploring: r.Exploring, Explore: []model.GrillExploreRow{}, Messages: []model.GrillMessage{}}
		if err := json.Unmarshal([]byte(r.Spec), &gq.GrillQuestionSpec); err != nil {
			return nil, fmt.Errorf("grill: question %q: %w", r.ID, err)
		}
		if r.Answer != "" {
			if err := json.Unmarshal([]byte(r.Answer), &gq.Answer); err != nil {
				return nil, fmt.Errorf("grill: question %q answer: %w", r.ID, err)
			}
		}
		if r.Explore != "" {
			if err := json.Unmarshal([]byte(r.Explore), &gq.Explore); err != nil {
				return nil, fmt.Errorf("grill: question %q explore: %w", r.ID, err)
			}
		}
		out[i] = gq
	}
	return out, nil
}

// List returns every grill, most recently changed first.
func (s *Store) List(ctx context.Context) ([]model.GrillSummary, error) {
	rows, err := s.q.ListGrillSessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.GrillSummary, len(rows))
	for i, r := range rows {
		out[i] = model.GrillSummary{
			ID: r.ID, Topic: r.Topic, Intent: r.Intent, Status: r.Status, Questions: int(r.Questions), Answered: int(r.Answered), UpdatedAt: r.UpdatedAt,
		}
	}
	return out, nil
}

// Delete removes a grill and everything recorded on it.
func (s *Store) Delete(ctx context.Context, id string) error {
	if err := s.q.DeleteGrillSession(ctx, id); err != nil {
		return err
	}
	s.changed("")
	return nil
}

// tx runs fn in a transaction on grill id, then bumps its updated_at and touched_at and wakes its waiters. The grill must
// exist beforehand unless create is set, since fn creates it.
func (s *Store) tx(ctx context.Context, id string, create bool, fn func(*db.Queries) error) error {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.q.WithTx(tx)
	if !create {
		if _, err := s.row(ctx, q, id); err != nil {
			return err
		}
	}
	if err := fn(q); err != nil {
		return err
	}
	if err := q.TouchGrillSession(ctx, db.TouchGrillSessionParams{Stamp: s.stamp(), ID: id}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if create {
		s.changed("")
	}
	s.changed(id)
	return nil
}

// openTx is tx on a grill that is not finished.
func (s *Store) openTx(ctx context.Context, id string, fn func(*db.Queries, db.GrillSession) error) error {
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		r, err := s.row(ctx, q, id)
		if err != nil {
			return err
		}
		if r.Status == "finished" {
			return errors.New("validation: the grill is finished")
		}
		return fn(q, r)
	})
}

func appendEvent(ctx context.Context, q *db.Queries, id, thread, kind string, data any, now string) (int64, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	return q.InsertGrillEvent(ctx, db.InsertGrillEventParams{SessionID: id, Thread: thread, Kind: kind, Data: string(b), CreatedAt: now})
}

func (s *Store) watch(id string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.watchers[id]
	if !ok {
		c = make(chan struct{})
		s.watchers[id] = c
	}
	return c
}

func (s *Store) changed(id string) {
	s.mu.Lock()
	for w, c := range s.watchers {
		// "" is the list changing, maybe by another process deleting a grill whose waiters must see it gone.
		if id == "" || w == id {
			close(c)
			delete(s.watchers, w)
		}
	}
	s.mu.Unlock()
	if s.OnChange != nil {
		s.OnChange(id)
	}
}

// Follow reports, like its own, the grill changes other processes sharing the database make: the
// MCP-serving window's agent, or the user in a --new-window instance. See guide.FollowTables.
func (s *Store) Follow(ctx context.Context, every time.Duration) {
	guide.FollowTables(ctx, every, "grill", guide.Tables{
		Fingerprint: func(ctx context.Context) (string, string, error) {
			fp, err := s.q.GrillSessionFingerprint(ctx)
			return fp.Ids, fp.Updated, err
		},
		UpdatedAfter: s.q.ListGrillSessionsTouchedAfter,
		ChangesAfter: func(ctx context.Context, seq int64) ([]guide.Change, error) {
			rows, err := s.q.ListGrillChangesAfter(ctx, seq)
			out := make([]guide.Change, len(rows))
			for i, r := range rows {
				out[i] = guide.Change{ID: r.SessionID, Seq: r.Seq}
			}
			return out, err
		},
	}, s.changed)
}
