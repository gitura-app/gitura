package grill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"gitura/internal/db"
	"gitura/internal/model"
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
	Note *string
}

// Update applies an agent's changes to an open grill.
func (s *Store) Update(ctx context.Context, id string, u Update) error {
	return s.openTx(ctx, id, func(q *db.Queries, _ db.GrillSession) error {
		return s.update(ctx, q, id, u)
	})
}

func (s *Store) update(ctx context.Context, q *db.Queries, id string, u Update) error {
	r, err := s.row(ctx, q, id)
	if err != nil {
		return err
	}
	// Reopened first, so a question reopened here takes a changed recommendation as updated.
	rows, err := reopen(ctx, q, id, u.Reopen)
	if err != nil {
		return err
	}
	for _, step := range []func() error{
		func() error { return s.putQuestions(ctx, q, r, rows, u.Questions) },
		func() error { return putAnswers(ctx, q, id, u.Answers) },
		func() error { return s.putExplore(ctx, q, id, u.Explore) },
		func() error { return s.putReplies(ctx, q, id, u.Replies) },
		func() error { return putTerms(ctx, q, r, u.Terms) },
		func() error { return putNote(ctx, q, id, u.Note) },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// reopen clears the answers of questions ids and returns the grill's questions as they then stand.
func reopen(ctx context.Context, q *db.Queries, id string, ids []string) ([]db.ListGrillQuestionsRow, error) {
	rows, err := q.ListGrillQuestions(ctx, id)
	if err != nil || len(ids) == 0 {
		return rows, err
	}
	for _, qid := range ids {
		if !slices.ContainsFunc(rows, func(r db.ListGrillQuestionsRow) bool { return r.ID == qid }) {
			return nil, fmt.Errorf("%w: question %q", ErrNotFound, qid)
		}
		if err := q.SetGrillQuestionAnswer(ctx, db.SetGrillQuestionAnswerParams{Status: "reopened", Answer: "", SessionID: id, ID: qid}); err != nil {
			return nil, err
		}
	}
	return q.ListGrillQuestions(ctx, id)
}

func putNote(ctx context.Context, q *db.Queries, id string, note *string) error {
	if note == nil {
		return nil
	}
	text := strings.TrimSpace(*note)
	if err := checkLen("note", text, maxText); err != nil {
		return err
	}
	return q.SetGrillNote(ctx, db.SetGrillNoteParams{Note: text, ID: id})
}

// putQuestions inserts new questions and replaces known ones. A changed recommendation on a question the
// user has not answered is marked updated; an answer the new version no longer allows reopens it.
func (s *Store) putQuestions(ctx context.Context, q *db.Queries, r db.GrillSession, rows []db.ListGrillQuestionsRow, specs []model.GrillQuestionSpec) error {
	var axes []model.GrillAxis
	if err := json.Unmarshal([]byte(r.Axes), &axes); err != nil {
		return err
	}
	byID, known, err := questionIndex(rows, specs)
	if err != nil {
		return err
	}
	position := len(rows)
	for _, spec := range specs {
		spec, err := normalizeQuestion(spec, axes, known)
		if err != nil {
			return err
		}
		if row, ok := byID[spec.ID]; ok {
			err = replaceQuestion(ctx, q, r.ID, row, spec)
		} else {
			err = insertQuestion(ctx, q, r.ID, spec, position)
			position++
		}
		if err != nil {
			return err
		}
	}
	if position > maxQuestions {
		return fmt.Errorf("validation: a grill has at most %d questions", maxQuestions)
	}
	return nil
}

// questionIndex returns the stored questions by ID and whether an ID is stored or among specs, for deps;
// specs must not give an ID twice.
func questionIndex(rows []db.ListGrillQuestionsRow, specs []model.GrillQuestionSpec) (map[string]db.ListGrillQuestionsRow, func(string) bool, error) {
	byID := make(map[string]db.ListGrillQuestionsRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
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

func insertQuestion(ctx context.Context, q *db.Queries, id string, spec model.GrillQuestionSpec, position int) error {
	b, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return q.InsertGrillQuestion(ctx, db.InsertGrillQuestionParams{SessionID: id, ID: spec.ID, Position: int64(position), Spec: string(b)})
}

func replaceQuestion(ctx context.Context, q *db.Queries, id string, row db.ListGrillQuestionsRow, spec model.GrillQuestionSpec) error {
	var was model.GrillQuestionSpec
	if err := json.Unmarshal([]byte(row.Spec), &was); err != nil {
		return err
	}
	b, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	recChanged := !reflect.DeepEqual(was.Rec, spec.Rec)
	updated := row.Updated || (row.Status != "answered" && recChanged)
	if err := q.SetGrillQuestionSpec(ctx, db.SetGrillQuestionSpecParams{Spec: string(b), Updated: updated, SessionID: id, ID: spec.ID}); err != nil {
		return err
	}
	if err := dropStaleExplore(ctx, q, id, row, was, spec); err != nil {
		return err
	}
	keep, err := answerStands(spec, row.Answer, recChanged)
	if err != nil || keep {
		return err
	}
	return q.SetGrillQuestionAnswer(ctx, db.SetGrillQuestionAnswerParams{Status: "reopened", Answer: "", SessionID: id, ID: spec.ID})
}

// dropStaleExplore clears the comparison rows when the option keys change, as the rows are per option. A pending
// request still stands.
func dropStaleExplore(ctx context.Context, q *db.Queries, id string, row db.ListGrillQuestionsRow, was, spec model.GrillQuestionSpec) error {
	if row.Explore == "" || reflect.DeepEqual(optionKeys(was), optionKeys(spec)) {
		return nil
	}
	return q.SetGrillQuestionExplore(ctx, db.SetGrillQuestionExploreParams{Explore: "", Exploring: row.Exploring, SessionID: id, ID: spec.ID})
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
func answerStands(spec model.GrillQuestionSpec, raw string, recChanged bool) (bool, error) {
	if raw == "" {
		return true, nil
	}
	var a model.GrillAnswer
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return false, err
	}
	return checkAnswer(spec, &a) == nil && (a.Kind != "accept" || !recChanged), nil
}

func putAnswers(ctx context.Context, q *db.Queries, id string, answers []Answered) error {
	for _, a := range answers {
		spec, err := questionSpec(ctx, q, id, a.QuestionID)
		if err != nil {
			return err
		}
		if err := checkAnswer(spec, &a.Answer); err != nil {
			return err
		}
		b, err := json.Marshal(a.Answer)
		if err != nil {
			return err
		}
		if err := q.SetGrillQuestionAnswer(ctx, db.SetGrillQuestionAnswerParams{Status: "answered", Answer: string(b), SessionID: id, ID: a.QuestionID}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) putExplore(ctx context.Context, q *db.Queries, id string, explored []Explored) error {
	for _, e := range explored {
		spec, err := questionSpec(ctx, q, id, e.QuestionID)
		if err != nil {
			return err
		}
		if err := checkExplore(spec, e.Rows); err != nil {
			return err
		}
		b, err := json.Marshal(e.Rows)
		if err != nil {
			return err
		}
		if err := q.SetGrillQuestionExplore(ctx, db.SetGrillQuestionExploreParams{Explore: string(b), Exploring: false, SessionID: id, ID: e.QuestionID}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) putReplies(ctx context.Context, q *db.Queries, id string, replies []Reply) error {
	now := s.stamp()
	for i, r := range replies {
		body := strings.TrimSpace(r.BodyMD)
		if body == "" {
			return fmt.Errorf("validation: replies[%d].body_md is empty", i)
		}
		if err := checkLen(fmt.Sprintf("replies[%d].body_md", i), body, maxMarkdown); err != nil {
			return err
		}
		if r.QuestionID != "" {
			if _, err := questionSpec(ctx, q, id, r.QuestionID); err != nil {
				return err
			}
		}
		if _, err := appendEvent(ctx, q, id, r.QuestionID, KindMessage, messageData{Author: "agent", Body: body}, now); err != nil {
			return err
		}
	}
	return nil
}

func putTerms(ctx context.Context, q *db.Queries, r db.GrillSession, terms []model.GrillTerm) error {
	if len(terms) == 0 {
		return nil
	}
	var have []model.GrillTerm
	if err := json.Unmarshal([]byte(r.Terms), &have); err != nil {
		return err
	}
	merged, err := normalizeTerms(have, terms)
	if err != nil {
		return err
	}
	b, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	return q.SetGrillTerms(ctx, db.SetGrillTermsParams{Terms: string(b), ID: r.ID})
}

func questionSpec(ctx context.Context, q *db.Queries, id, qid string) (model.GrillQuestionSpec, error) {
	specs, err := questionSpecs(ctx, q, id)
	if err != nil {
		return model.GrillQuestionSpec{}, err
	}
	spec, ok := specs[qid]
	if !ok {
		return spec, fmt.Errorf("%w: question %q", ErrNotFound, qid)
	}
	return spec, nil
}

func questionSpecs(ctx context.Context, q *db.Queries, id string) (map[string]model.GrillQuestionSpec, error) {
	rows, err := q.ListGrillQuestions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.GrillQuestionSpec, len(rows))
	for _, r := range rows {
		var spec model.GrillQuestionSpec
		if err := json.Unmarshal([]byte(r.Spec), &spec); err != nil {
			return nil, fmt.Errorf("grill: question %q: %w", r.ID, err)
		}
		out[r.ID] = spec
	}
	return out, nil
}

// SetVisual stores a new version of the grill's visual, which is then up to date and no longer drawing.
func (s *Store) SetVisual(ctx context.Context, id, kind, html, note string) error {
	if strings.TrimSpace(html) == "" {
		return errors.New("validation: the visual's HTML is empty")
	}
	if err := errors.Join(checkLen("html", html, maxVisual), checkLen("note", note, maxTitle)); err != nil {
		return err
	}
	return s.editVisual(ctx, id, func(m *visualMeta) error {
		if kind == "" {
			kind = m.Kind
		}
		if kind != "prototype" && kind != "diagram" {
			return fmt.Errorf("validation: kind %q must be prototype or diagram", kind)
		}
		*m = visualMeta{Kind: kind, Version: m.Version + 1, Note: strings.TrimSpace(note)}
		return nil
	}, &html)
}

// SetDrawing marks whether the agent is drawing the visual; a draw that ends without a new version
// leaves why, failed, in the visual's discussion.
func (s *Store) SetDrawing(ctx context.Context, id string, drawing bool, failed string) error {
	failed = strings.TrimSpace(failed)
	if err := checkLen("note", failed, maxMarkdown); err != nil {
		return err
	}
	return s.editVisual(ctx, id, func(m *visualMeta) error {
		m.Drawing = drawing
		return nil
	}, nil, Reply{BodyMD: failed})
}

// editVisual changes the visual's metadata, its HTML when html is set, and adds the non-empty replies.
func (s *Store) editVisual(ctx context.Context, id string, edit func(*visualMeta) error, html *string, replies ...Reply) error {
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		r, err := s.row(ctx, q, id)
		if err != nil {
			return err
		}
		m, err := readVisual(r.Visual)
		if err != nil {
			return err
		}
		if err := edit(&m); err != nil {
			return err
		}
		if html == nil {
			html = &r.VisualHtml
		}
		if err := writeVisual(ctx, q, id, m, *html); err != nil {
			return err
		}
		return s.putReplies(ctx, q, id, slices.DeleteFunc(replies, func(r Reply) bool { return r.BodyMD == "" }))
	})
}

func readVisual(data string) (visualMeta, error) {
	var m visualMeta
	if data == "" {
		return m, nil
	}
	return m, json.Unmarshal([]byte(data), &m)
}

func writeVisual(ctx context.Context, q *db.Queries, id string, m visualMeta, html string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return q.SetGrillVisual(ctx, db.SetGrillVisualParams{Visual: string(b), VisualHtml: html, ID: id})
}

// Finish marks a grill finished with its design doc at doc, relative to the project or absolute inside it;
// "" keeps the doc path the grill started with. Every send so far counts as handled.
func (s *Store) Finish(ctx context.Context, id, doc string) error {
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		r, err := s.row(ctx, q, id)
		if err != nil {
			return err
		}
		if doc == "" {
			doc = r.Doc
		}
		if doc, err = docPath(r.Project, doc); err != nil {
			return err
		}
		return q.FinishGrill(ctx, db.FinishGrillParams{Doc: doc, ID: id})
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
func (s *Store) listen(ctx context.Context, id string, handled int64, until time.Time) error {
	n, err := s.q.SetGrillListening(ctx, db.SetGrillListeningParams{
		HandledSeq: handled, ListenUntil: until.UTC().Format(timeLayout), TouchedAt: s.stamp(), ID: id,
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
		woke := s.watch(id)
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
	if _, err := s.row(ctx, s.q, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListGrillEvents(ctx, db.ListGrillEventsParams{SessionID: id, Seq: after})
	if err != nil {
		return nil, err
	}
	out := []Send{}
	for _, e := range rows {
		if e.Kind != KindSend {
			continue
		}
		var d sendData
		if err := json.Unmarshal([]byte(e.Data), &d); err != nil {
			return nil, err
		}
		out = append(out, Send{Seq: e.Seq, CreatedAt: e.CreatedAt, Actions: d.Actions, Subagent: d.Subagent})
	}
	return out, nil
}
