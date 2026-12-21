package grill

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/internal/agentstore"
	"app/internal/model"
	"app/models"
)

// Reply is the agent's message in a question's discussion, or the visual's when QuestionID is "".
type Reply struct {
	QuestionID string `json:"question_id,omitempty" jsonschema:"the question the reply is about; omit for the visual's discussion"`
	BodyMD     string `json:"body_md" jsonschema:"markdown reply to the user"`
}

// Explored is the pros and cons the agent wrote for a question's options.
type Explored struct {
	QuestionID string                  `json:"question_id"`
	Rows       []model.GrillExploreRow `json:"rows" jsonschema:"one row per option, in the options' order"`
}

// Answered is an answer the user gave the agent outside gitura, e.g. typed in the terminal.
type Answered struct {
	QuestionID string            `json:"question_id"`
	Answer     model.GrillAnswer `json:"answer"`
}

// Update is what the agent changes on a grill after handling a send.
type Update struct {
	// Questions are new questions, appended, or new versions of known ones, by ID.
	Questions []model.GrillQuestionSpec
	// Reopen are answered questions to ask again, e.g. when visual feedback contradicts their answer.
	Reopen  []string
	Answers []Answered
	Replies []Reply
	Explore []Explored
	// Terms are merged in by name.
	Terms []model.GrillTerm
	// Note, when set, replaces the note shown above the questions.
	Note    *string
	Settled *bool
	// AfterSeq, when set, acknowledges every send up to it, as a wait with it would.
	AfterSeq int64
}

// Update applies an agent's changes to an open grill.
func (s *Store) Update(ctx context.Context, id string, u Update) error {
	var topic string
	err := s.openTx(ctx, id, func(ctx context.Context, r models.GrillSession) error {
		topic = r.Topic
		if err := s.update(ctx, id, u); err != nil {
			return err
		}
		if u.AfterSeq <= r.HandledSeq {
			return nil
		}
		return s.setSession(ctx, id, db.Values{"handled_seq": u.AfterSeq})
	})
	switch {
	case err != nil:
	case len(u.Replies) > 0:
		s.notice(id, topic, "An agent replied.")
	case len(u.Questions) > 0 || len(u.Reopen) > 0:
		s.notice(id, topic, "Questions are waiting for your answers.")
	}
	return err
}

func (s *Store) update(ctx context.Context, id string, u Update) error {
	r, err := s.row(ctx, id)
	if err != nil {
		return err
	}
	// Reopened first, so a question reopened here takes a changed recommendation as updated.
	rows, err := s.reopen(ctx, id, u.Reopen)
	if err != nil {
		return err
	}
	for _, step := range []func() error{
		// Before putQuestions, so a new question clears settled even when this update sets it.
		func() error { return s.putSettled(ctx, id, u.Settled) },
		func() error { return s.putQuestions(ctx, r, rows, u.Questions) },
		func() error { return s.putAnswers(ctx, id, u.Answers) },
		func() error { return s.putExplore(ctx, id, u.Explore) },
		func() error { return s.putReplies(ctx, id, u.Replies) },
		func() error { return s.putTerms(ctx, r, u.Terms) },
		func() error { return s.putNote(ctx, id, u.Note) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// setAnswer sets a question's status and answer, nil for none, and clears its updated mark.
func (s *Store) setAnswer(ctx context.Context, id, qid, status string, a *model.GrillAnswer) error {
	values := db.Values{"status": status, "answer": nil, "updated": false}
	if a != nil {
		values["answer"] = db.JSON[model.GrillAnswer]{V: *a}
	}
	_, err := s.question(id, qid).Update(ctx, values)
	return err
}

// reopen clears the answers of questions ids and returns the grill's questions as they then stand.
func (s *Store) reopen(ctx context.Context, id string, ids []string) ([]models.GrillQuestion, error) {
	rows, err := s.questions(id).OrderBy("position").Get(ctx)
	if err != nil || len(ids) == 0 {
		return rows, err
	}
	for _, qid := range ids {
		if !slices.ContainsFunc(rows, func(r models.GrillQuestion) bool { return r.Key == qid }) {
			return nil, fmt.Errorf("%w: question %q", ErrNotFound, qid)
		}
		if err := s.setAnswer(ctx, id, qid, "reopened", nil); err != nil {
			return nil, err
		}
	}
	return s.questions(id).OrderBy("position").Get(ctx)
}

func (s *Store) putSettled(ctx context.Context, id string, settled *bool) error {
	if settled == nil {
		return nil
	}
	return s.setSession(ctx, id, db.Values{"settled": *settled})
}

func (s *Store) putNote(ctx context.Context, id string, note *string) error {
	if note == nil {
		return nil
	}
	text := strings.TrimSpace(*note)
	if err := agentstore.CheckLen("note", text, maxText); err != nil {
		return err
	}
	return s.setSession(ctx, id, db.Values{"note": text})
}

// putQuestions inserts new questions and replaces known ones. A changed recommendation on a question the
// user has not answered is marked updated; an answer the new version no longer allows reopens it.
func (s *Store) putQuestions(ctx context.Context, r models.GrillSession, rows []models.GrillQuestion, specs []model.GrillQuestionSpec) error {
	byID, known, err := questionIndex(rows, specs)
	if err != nil {
		return err
	}
	position := len(rows)
	for _, spec := range specs {
		spec, err := normalizeQuestion(spec, r.Axes.V, known)
		if err != nil {
			return err
		}
		if row, ok := byID[spec.ID]; ok {
			err = s.replaceQuestion(ctx, r.ID, row, spec)
		} else {
			err = s.insertQuestion(ctx, r.ID, spec, position)
			position++
		}
		if err != nil {
			return err
		}
	}
	if position > maxQuestions {
		return fmt.Errorf("validation: a grill has at most %d questions", maxQuestions)
	}
	if position > len(rows) {
		return s.setSession(ctx, r.ID, db.Values{"settled": false})
	}
	return nil
}

// questionIndex returns the stored questions by ID and whether an ID is stored or among specs, for deps;
// specs must not give an ID twice.
func questionIndex(rows []models.GrillQuestion, specs []model.GrillQuestionSpec) (map[string]models.GrillQuestion, func(string) bool, error) {
	byID := make(map[string]models.GrillQuestion, len(rows))
	for _, row := range rows {
		byID[row.Key] = row
	}
	batch := map[string]bool{}
	for _, spec := range specs {
		if batch[spec.ID] {
			return nil, nil, fmt.Errorf("validation: question %s is given twice", spec.ID)
		}
		batch[spec.ID] = true
	}
	known := func(qid string) bool { _, ok := byID[qid]; return ok || batch[qid] }
	return byID, known, nil
}

func (s *Store) replaceQuestion(ctx context.Context, id string, row models.GrillQuestion, spec model.GrillQuestionSpec) error {
	was := row.Spec.V
	recChanged := !reflect.DeepEqual(was.Rec, spec.Rec)
	updated := row.Updated || (row.Status != "answered" && recChanged)
	values := db.Values{"spec": db.JSON[model.GrillQuestionSpec]{V: spec}, "updated": updated}
	// The comparison rows are per option, so they go when the option keys change; a pending request still stands.
	if row.Explore != nil && !reflect.DeepEqual(optionKeys(was), optionKeys(spec)) {
		values["explore"] = nil
	}
	if _, err := s.question(id, spec.ID).Update(ctx, values); err != nil {
		return err
	}
	if answerStands(spec, row.Answer, recChanged) {
		return nil
	}
	return s.setAnswer(ctx, id, spec.ID, "reopened", nil)
}

func optionKeys(spec model.GrillQuestionSpec) []string {
	keys := make([]string, len(spec.Options))
	for i, o := range spec.Options {
		keys[i] = o.Key
	}
	return keys
}

// answerStands reports whether a stored answer still fits the rewritten question. An accept means whatever the
// recommendation was, so it lapses when the recommendation changes.
func answerStands(spec model.GrillQuestionSpec, stored *db.JSON[model.GrillAnswer], recChanged bool) bool {
	if stored == nil {
		return true
	}
	a := stored.V
	return checkAnswer(spec, &a) == nil && (a.Kind != "accept" || !recChanged)
}

func (s *Store) putAnswers(ctx context.Context, id string, answers []Answered) error {
	for _, a := range answers {
		spec, err := s.questionSpec(ctx, id, a.QuestionID)
		if err != nil {
			return err
		}
		if err := checkAnswer(spec, &a.Answer); err != nil {
			return err
		}
		if err := s.setAnswer(ctx, id, a.QuestionID, "answered", &a.Answer); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) putExplore(ctx context.Context, id string, explored []Explored) error {
	for _, e := range explored {
		spec, err := s.questionSpec(ctx, id, e.QuestionID)
		if err != nil {
			return err
		}
		if err := checkExplore(spec, e.Rows); err != nil {
			return err
		}
		values := db.Values{"explore": db.JSON[[]model.GrillExploreRow]{V: e.Rows}, "exploring": false}
		if _, err := s.question(id, e.QuestionID).Update(ctx, values); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) putReplies(ctx context.Context, id string, replies []Reply) error {
	now := agentstore.Stamp(s.now())
	for i, r := range replies {
		body := strings.TrimSpace(r.BodyMD)
		if body == "" {
			return fmt.Errorf("validation: replies[%d].body_md is empty", i)
		}
		if err := agentstore.CheckLen(fmt.Sprintf("replies[%d].body_md", i), body, maxMarkdown); err != nil {
			return err
		}
		if r.QuestionID != "" {
			if _, err := s.questionSpec(ctx, id, r.QuestionID); err != nil {
				return err
			}
		}
		if err := s.appendEvent(ctx, id, r.QuestionID, KindMessage, models.GrillDetail{Author: "agent", Body: body}, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) putTerms(ctx context.Context, r models.GrillSession, terms []model.GrillTerm) error {
	if len(terms) == 0 {
		return nil
	}
	merged, err := normalizeTerms(r.Terms.V, terms)
	if err != nil {
		return err
	}
	return s.setSession(ctx, r.ID, db.Values{"terms": db.JSON[[]model.GrillTerm]{V: merged}})
}

func (s *Store) questionSpec(ctx context.Context, id, qid string) (model.GrillQuestionSpec, error) {
	r, err := s.question(id, qid).First(ctx)
	if db.IsNotFound(err) {
		return model.GrillQuestionSpec{}, fmt.Errorf("%w: question %q", ErrNotFound, qid)
	}
	return r.Spec.V, err
}

func (s *Store) questionSpecs(ctx context.Context, id string) (map[string]model.GrillQuestionSpec, error) {
	rows, err := s.questions(id).Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.GrillQuestionSpec, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Spec.V
	}
	return out, nil
}

// SetVisual stores a new version of the grill's visual, which is then up to date and no longer drawing.
func (s *Store) SetVisual(ctx context.Context, id, kind, html, note string) error {
	if strings.TrimSpace(html) == "" {
		return errors.New("validation: the visual's HTML is empty")
	}
	if err := errors.Join(agentstore.CheckLen("html", html, maxVisual), s.Limits.CheckBytes("html", len(html)), agentstore.CheckLen("note", note, maxTitle)); err != nil {
		return err
	}
	return s.editVisual(ctx, id, func(m *models.GrillVisualMeta) error {
		if kind == "" {
			kind = m.Kind
		}
		if kind != "prototype" && kind != "diagram" {
			return fmt.Errorf("validation: kind %q must be prototype or diagram", kind)
		}
		*m = models.GrillVisualMeta{Kind: kind, Version: m.Version + 1, Note: strings.TrimSpace(note)}
		return nil
	}, &html)
}

// SetDrawing marks whether the agent is drawing the visual; a draw that ends without a new version
// leaves why, failed, in the visual's discussion.
func (s *Store) SetDrawing(ctx context.Context, id string, drawing bool, failed string) error {
	failed = strings.TrimSpace(failed)
	if err := agentstore.CheckLen("note", failed, maxMarkdown); err != nil {
		return err
	}
	return s.editVisual(ctx, id, func(m *models.GrillVisualMeta) error {
		m.Drawing = drawing
		return nil
	}, nil, Reply{BodyMD: failed})
}

// editVisual changes the visual's metadata, its HTML when html is set, and adds the non-empty replies.
func (s *Store) editVisual(ctx context.Context, id string, edit func(*models.GrillVisualMeta) error, html *string, replies ...Reply) error {
	return s.edit(ctx, id, func(ctx context.Context) error {
		r, err := s.row(ctx, id)
		if err != nil {
			return err
		}
		m := r.Visual.V
		if err := edit(&m); err != nil {
			return err
		}
		values := db.Values{"visual": db.JSON[models.GrillVisualMeta]{V: m}}
		if html != nil {
			values["visual_html"] = *html
		}
		if err := s.setSession(ctx, id, values); err != nil {
			return err
		}
		return s.putReplies(ctx, id, slices.DeleteFunc(replies, func(r Reply) bool { return r.BodyMD == "" }))
	})
}

// Finish marks a grill finished with its design doc at doc, relative to the project or absolute inside it;
// "" keeps the doc path the grill started with. Every send so far counts as handled.
func (s *Store) Finish(ctx context.Context, id, doc string) error {
	return s.edit(ctx, id, func(ctx context.Context) error {
		r, err := s.row(ctx, id)
		if err != nil {
			return err
		}
		if doc == "" {
			doc = r.Doc
		}
		if doc, err = docPath(r.Project, doc); err != nil {
			return err
		}
		last, err := s.events().WhereEq("session_id", id).Max[*int64](ctx, "id")
		if err != nil {
			return err
		}
		handled := r.HandledSeq
		if last != nil {
			handled = max(handled, *last)
		}
		return s.setSession(ctx, id, db.Values{"status": "finished", "doc": doc, "handled_seq": handled})
	})
}

// Wait returns the sends after seq after, waiting up to timeout for one to arrive; none when the timeout
// passes first. Calling it acknowledges every send up to after, and marks the agent listening while it runs.
func (s *Store) Wait(ctx context.Context, id string, after int64, timeout time.Duration) ([]Send, error) {
	if err := s.listen(ctx, id, after, s.now().Add(timeout+listenGrace)); err != nil {
		return nil, err
	}
	sends, err := s.wait(ctx, id, after, timeout)
	until := s.now().Add(listenGrace)
	if ctx.Err() != nil {
		// The agent went away mid-wait: nobody listens any more.
		until = s.now()
	}
	if lerr := s.listen(context.WithoutCancel(ctx), id, after, until); lerr != nil && !errors.Is(lerr, ErrNotFound) {
		err = errors.Join(err, lerr)
	}
	return sends, err
}

// listen bumps touched_at, not updated_at: an agent waiting is no edit, and mustn't lift the grill up the list.
// It writes through db.Table, which leaves updated_at alone.
func (s *Store) listen(ctx context.Context, id string, handled int64, until time.Time) error {
	n, err := db.Table("grill_sessions").WhereEq("user_id", s.user).WhereEq("id", id).Update(ctx, db.Values{
		"handled_seq":  db.Raw("CASE WHEN handled_seq < ? THEN ? ELSE handled_seq END", handled, handled),
		"listen_until": until.UTC().Truncate(time.Millisecond),
		"touched_at":   agentstore.Stamp(s.now()),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.changed(id)
	return nil
}

func (s *Store) wait(ctx context.Context, id string, after int64, timeout time.Duration) ([]Send, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		// Watch before reading, so a send logged between the read and the wait still wakes it.
		woke := s.watchers.Watch(id)
		sends, err := s.Sends(ctx, id, after)
		if err != nil || len(sends) > 0 {
			return sends, err
		}
		select {
		case <-woke:
		case <-timer.C:
			return []Send{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Sends returns a grill's sends after seq after.
func (s *Store) Sends(ctx context.Context, id string, after int64) ([]Send, error) {
	if _, err := s.row(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.events().WhereEq("session_id", id).WhereEq("kind", KindSend).WhereGt("id", after).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Send, len(rows))
	for i, e := range rows {
		out[i] = Send{Seq: e.ID, CreatedAt: agentstore.FormatStamp(e.CreatedAt), Actions: e.Data.V.Actions, Subagent: e.Data.V.Subagent}
	}
	return out, nil
}
