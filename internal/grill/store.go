package grill

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/guide"
	imodel "app/internal/model"
	"app/models"
)

// Event kinds in a grill's log.
const (
	// KindSend is the user sending actions; agents wait on these.
	KindSend = "send"
	// KindMessage is a discussion message on a question, or on the visual when its thread is "".
	KindMessage = "message"
)

// timeLayout has a fixed width so timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// listenGrace is how long an agent counts as listening after a wait returns, for it to call the next one.
const listenGrace = 15 * time.Second

// ErrNotFound is returned for a grill or question that does not exist.
var ErrNotFound = errors.New("notfound: no such design grill or question")

// Send is one batch of actions the user sent to the agent.
type Send struct {
	Seq       int64                `json:"seq"`
	CreatedAt string               `json:"created_at"`
	Actions   []imodel.GrillAction `json:"actions"`
	// Subagent is the user's Use subagent choice when sending: draw and research in a subagent.
	Subagent bool `json:"subagent"`
}

// Store keeps one user's design grills and wakes waiters when one changes. Its methods take a context carrying
// the Laravel application (see laravel.App.Context).
type Store struct {
	user int64
	now  func() time.Time

	mu       sync.Mutex
	watchers map[string]chan struct{}
	// OnChange, when set, is called after every change to a grill, outside any lock; "" is the list changing.
	OnChange func(sessionID string)
	// Limits caps the grills not finished and the size of a visual's HTML.
	Limits guide.Limits
	// OnNotice, when set, is called when an agent starts a grill, asks questions or replies, outside any lock.
	OnNotice func(imodel.Notice)
}

// NewStore returns the design grill store of the user with ID user.
func NewStore(user int64) *Store {
	return &Store{user: user, now: time.Now, watchers: map[string]chan struct{}{}}
}

func (s *Store) stamp() time.Time {
	return s.now().UTC().Truncate(time.Millisecond)
}

func (s *Store) sessions() *model.Builder[models.GrillSession] {
	return model.Query[models.GrillSession]().WhereEq("user_id", s.user)
}

func (s *Store) questions(id string) *model.Builder[models.GrillQuestion] {
	return model.Query[models.GrillQuestion]().WhereEq("user_id", s.user).WhereEq("session_id", id)
}

func (s *Store) question(id, qid string) *model.Builder[models.GrillQuestion] {
	return s.questions(id).WhereEq("key", qid)
}

func (s *Store) events() *model.Builder[models.GrillEvent] {
	return model.Query[models.GrillEvent]().WhereEq("user_id", s.user)
}

// Start is what an agent starts a grill with.
type Start struct {
	Topic     string
	Intent    string
	Doc       string
	Project   string
	Axes      []imodel.GrillAxis
	Terms     []imodel.GrillTerm
	Questions []imodel.GrillQuestionSpec
	Note      string
}

// Create stores a new grill with its first round of questions.
func (s *Store) Create(ctx context.Context, in Start) (imodel.GrillSession, error) {
	in.Topic, in.Intent = strings.TrimSpace(in.Topic), strings.TrimSpace(in.Intent)
	if in.Topic == "" {
		return imodel.GrillSession{}, errors.New("validation: topic is required")
	}
	if err := errors.Join(guide.CheckLen("topic", in.Topic, maxTitle), guide.CheckLen("intent", in.Intent, maxText)); err != nil {
		return imodel.GrillSession{}, err
	}
	doc, err := docPath(in.Project, in.Doc)
	if err != nil {
		return imodel.GrillSession{}, err
	}
	axes, err := normalizeAxes(in.Axes)
	if err != nil {
		return imodel.GrillSession{}, err
	}
	now := s.stamp()
	g := models.GrillSession{
		UserID: s.user, Topic: in.Topic, Intent: in.Intent, Doc: doc, Project: in.Project, Status: "open", UseSubagent: true,
		Axes: db.JSON[[]imodel.GrillAxis]{V: axes}, Terms: db.JSON[[]imodel.GrillTerm]{V: []imodel.GrillTerm{}},
		Staged: db.JSON[[]imodel.GrillAction]{V: []imodel.GrillAction{}}, CreatedAt: now, UpdatedAt: now, TouchedAt: now,
	}
	err = s.tx(ctx, "", func(ctx context.Context) (string, error) {
		open, err := s.sessions().WhereNe("status", "finished").Count(ctx)
		if err != nil {
			return "", err
		}
		if err := s.Limits.CheckOpen(open, "design grills that aren't finished", "Finish or delete some first."); err != nil {
			return "", err
		}
		if err := model.Create(ctx, &g); err != nil {
			return "", err
		}
		return g.ID, s.update(ctx, g.ID, Update{Questions: in.Questions, Terms: in.Terms, Note: &in.Note})
	})
	if err != nil {
		return imodel.GrillSession{}, err
	}
	s.notice(g.ID, g.Topic, "An agent started a design grill.")
	return s.Get(ctx, g.ID)
}

// notice reports what an agent did on grill id, about topic.
func (s *Store) notice(id, topic, body string) {
	if s.OnNotice != nil {
		s.OnNotice(imodel.Notice{Kind: imodel.NoticeGrill, Title: topic, Body: body, ID: id})
	}
}

// docPath returns doc relative to project, which must be absolute; doc defaults to docs/design.md and may
// be absolute when it lies inside project.
func docPath(project, doc string) (string, error) {
	if !filepath.IsAbs(project) {
		return "", fmt.Errorf("validation: project %q must be an absolute path", project)
	}
	if err := errors.Join(guide.CheckLen("project", project, maxText), guide.CheckLen("doc", doc, maxText)); err != nil {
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
	r, err := s.row(ctx, id)
	if err != nil {
		return "", err
	}
	return filepath.Join(r.Project, filepath.FromSlash(r.Doc)), nil
}

func (s *Store) row(ctx context.Context, id string) (models.GrillSession, error) {
	r, err := s.sessions().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return r, ErrNotFound
	}
	return r, err
}

// Get returns a grill with its questions, discussions, visual and what waits to be sent.
func (s *Store) Get(ctx context.Context, id string) (imodel.GrillSession, error) {
	// The log is read before the rows, with no transaction (each one on SQLite takes the write lock): every
	// write saves its rows and its event together, so the rows read after are at least as new as last_seq.
	events, err := s.events().WhereEq("session_id", id).OrderBy("id").Get(ctx)
	if err != nil {
		return imodel.GrillSession{}, err
	}
	r, err := s.row(ctx, id)
	if err != nil {
		return imodel.GrillSession{}, err
	}
	out := toSession(r)
	if out.Questions, err = s.listQuestions(ctx, id); err != nil {
		return imodel.GrillSession{}, err
	}
	for _, e := range events {
		out.LastSeq = e.ID
		addEvent(&out, e, r.HandledSeq)
	}
	return out, nil
}

func toSession(r models.GrillSession) imodel.GrillSession {
	m := r.Visual.V
	out := imodel.GrillSession{
		ID: r.ID, Topic: r.Topic, Intent: r.Intent, Doc: r.Doc, Project: r.Project, Status: r.Status, Note: r.Note,
		UseSubagent: r.UseSubagent, Axes: r.Axes.V, Terms: r.Terms.V, Staged: r.Staged.V, HandledSeq: r.HandledSeq,
		CreatedAt: format(r.CreatedAt), UpdatedAt: format(r.UpdatedAt), Pending: []imodel.GrillAction{},
		Visual: imodel.GrillVisual{
			Kind: m.Kind, Version: m.Version, Note: m.Note, HTML: r.VisualHTML, OutOfDate: m.OutOfDate, Drawing: m.Drawing,
			Messages: []imodel.GrillMessage{},
		},
	}
	if r.ListenUntil != nil {
		out.ListenUntil = format(*r.ListenUntil)
	}
	return out
}

func format(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// addEvent adds e to the grill it belongs to: a message to its thread, a send not yet handled to Pending.
func addEvent(out *imodel.GrillSession, e models.GrillEvent, handled int64) {
	d := e.Data.V
	switch e.Kind {
	case KindMessage:
		msg := imodel.GrillMessage{Seq: e.ID, Author: d.Author, Body: d.Body, CreatedAt: format(e.CreatedAt)}
		if e.Thread == "" {
			out.Visual.Messages = append(out.Visual.Messages, msg)
			return
		}
		if i := slices.IndexFunc(out.Questions, func(q imodel.GrillQuestion) bool { return q.ID == e.Thread }); i >= 0 {
			out.Questions[i].Messages = append(out.Questions[i].Messages, msg)
		}
	case KindSend:
		if e.ID <= handled {
			return
		}
		if !out.Working {
			out.Working, out.WorkingSince = true, format(e.CreatedAt)
		}
		out.Pending = append(out.Pending, d.Actions...)
	}
}

func (s *Store) listQuestions(ctx context.Context, id string) ([]imodel.GrillQuestion, error) {
	rows, err := s.questions(id).OrderBy("position").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]imodel.GrillQuestion, len(rows))
	for i, r := range rows {
		gq := imodel.GrillQuestion{
			GrillQuestionSpec: r.Spec.V, Status: r.Status, Updated: r.Updated, Exploring: r.Exploring,
			Explore: []imodel.GrillExploreRow{}, Messages: []imodel.GrillMessage{},
		}
		if r.Answer != nil {
			a := r.Answer.V
			gq.Answer = &a
		}
		if r.Explore != nil {
			gq.Explore = r.Explore.V
		}
		out[i] = gq
	}
	return out, nil
}

// summaryRow is a grill as List reads it.
type summaryRow struct {
	ID        string
	Topic     string
	Intent    string
	Status    string
	UpdatedAt time.Time
	Questions int
	Answered  int
}

// List returns every grill, most recently changed first.
func (s *Store) List(ctx context.Context) ([]imodel.GrillSummary, error) {
	rows, err := db.Table("grill_sessions").
		Select("grill_sessions.id", "grill_sessions.topic", "grill_sessions.intent", "grill_sessions.status", "grill_sessions.updated_at").
		SelectRaw("count(grill_questions.id) as questions").
		SelectRaw("count(case when grill_questions.status = 'answered' then 1 end) as answered").
		LeftJoin("grill_questions", "grill_questions.session_id", "=", "grill_sessions.id").
		WhereEq("grill_sessions.user_id", s.user).
		GroupBy("grill_sessions.id").
		OrderByDesc("grill_sessions.updated_at").
		Get[summaryRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]imodel.GrillSummary, len(rows))
	for i, r := range rows {
		out[i] = imodel.GrillSummary{
			ID: r.ID, Topic: r.Topic, Intent: r.Intent, Status: r.Status, Questions: r.Questions, Answered: r.Answered, UpdatedAt: format(r.UpdatedAt),
		}
	}
	return out, nil
}

// Delete removes a grill and everything recorded on it.
func (s *Store) Delete(ctx context.Context, id string) error {
	if _, err := s.sessions().WhereEq("id", id).Delete(ctx); err != nil {
		return err
	}
	s.changed("")
	return nil
}

// tx runs fn in a transaction on grill id, which must exist, then bumps its updated_at and touched_at and wakes
// its waiters. With id "", fn creates the grill and returns its ID.
func (s *Store) tx(ctx context.Context, id string, fn func(ctx context.Context) (string, error)) error {
	create := id == ""
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if !create {
			if err := s.lock(ctx, id); err != nil {
				return err
			}
		}
		var err error
		if id, err = fn(ctx); err != nil {
			return err
		}
		now := s.stamp()
		_, err = s.sessions().WhereEq("id", id).Update(ctx, db.Values{"updated_at": now, "touched_at": now})
		return err
	})
	if err != nil {
		return err
	}
	if create {
		s.changed("")
	}
	s.changed(id)
	return nil
}

// lock takes grill id's row lock for the rest of the transaction.
// Write transactions take it first: a write logs an event and then updates the row, and on MySQL the event's
// foreign-key check takes a shared lock on the row, which two writers deadlock upgrading.
func (s *Store) lock(ctx context.Context, id string) error {
	_, err := s.sessions().WhereEq("id", id).LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return ErrNotFound
	}
	return err
}

// edit is tx on an existing grill.
func (s *Store) edit(ctx context.Context, id string, fn func(ctx context.Context) error) error {
	return s.tx(ctx, id, func(ctx context.Context) (string, error) { return id, fn(ctx) })
}

// openTx is edit on a grill that is not finished.
func (s *Store) openTx(ctx context.Context, id string, fn func(context.Context, models.GrillSession) error) error {
	return s.edit(ctx, id, func(ctx context.Context) error {
		r, err := s.row(ctx, id)
		if err != nil {
			return err
		}
		if r.Status == "finished" {
			return errors.New("validation: the grill is finished")
		}
		return fn(ctx, r)
	})
}

// setSession sets values on grill id; tx bumps its updated_at.
func (s *Store) setSession(ctx context.Context, id string, values db.Values) error {
	_, err := s.sessions().WhereEq("id", id).Update(ctx, values)
	return err
}

func (s *Store) insertQuestion(ctx context.Context, id string, spec imodel.GrillQuestionSpec, position int) error {
	q := models.GrillQuestion{
		UserID: s.user, SessionID: id, Key: spec.ID, Position: position, Spec: db.JSON[imodel.GrillQuestionSpec]{V: spec}, Status: "open",
	}
	return model.Create(ctx, &q)
}

func (s *Store) appendEvent(ctx context.Context, id, thread, kind string, d models.GrillDetail, now time.Time) (int64, error) {
	e := models.GrillEvent{UserID: s.user, SessionID: id, Thread: thread, Kind: kind, Data: db.JSON[models.GrillDetail]{V: d}, CreatedAt: now}
	if err := model.Create(ctx, &e); err != nil {
		return 0, err
	}
	return e.ID, nil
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
			ids, err := s.sessions().OrderBy("id").Pluck[string](ctx, "id")
			if err != nil {
				return "", "", err
			}
			latest, err := s.sessions().Max[*time.Time](ctx, "touched_at")
			if err != nil || latest == nil {
				return strings.Join(ids, ","), "", err
			}
			return strings.Join(ids, ","), format(*latest), nil
		},
		UpdatedAfter: func(ctx context.Context, after string) ([]string, error) {
			t, err := parseStamp(after)
			if err != nil {
				return nil, err
			}
			return s.sessions().WhereGt("touched_at", t).Pluck[string](ctx, "id")
		},
		ChangesAfter: func(ctx context.Context, seq int64) ([]guide.Change, error) {
			rows, err := s.events().WhereGt("id", seq).OrderBy("id").Get(ctx)
			out := make([]guide.Change, len(rows))
			for i, r := range rows {
				out[i] = guide.Change{ID: r.SessionID, Seq: r.ID}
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
