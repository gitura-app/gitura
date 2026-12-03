package guide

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
	"gitura/internal/logger"
	"gitura/internal/model"
)

// Event kinds in a review's log.
const (
	KindVerdict        = "verdict"
	KindUserMessage    = "user_message"
	KindAgentMessage   = "agent_message"
	KindInlineComments = "inline_comments"
	KindStopsAdded     = "stops_added"
	KindFinished       = "finished"
	KindPublished      = "published"
	// KindAgentAttached is for other windows to notice an agent; Wait leaves it out.
	KindAgentAttached = "agent_attached"
)

// timeLayout has a fixed width so stored timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// Event is one entry of a review's log, in the order it happened; agents wait on these.
type Event struct {
	Seq       int64           `json:"seq"`
	StopID    string          `json:"stop_id,omitempty"`
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	CreatedAt string          `json:"created_at"`
}

// ErrNotFound is returned for a review or stop that does not exist.
var ErrNotFound = errors.New("notfound: no such guided review or stop")

// Store keeps guided reviews in the app's SQLite database and wakes waiters when one changes.
type Store struct {
	sql *sql.DB
	q   *db.Queries
	now func() time.Time

	mu       sync.Mutex
	watchers map[string]chan struct{}
	// OnChange, when set, is called after every change to a review, outside any lock.
	OnChange func(reviewID string)
}

// NewStore returns a Store over sqlDB, which must have the schema applied (see db.Open).
func NewStore(sqlDB *sql.DB) *Store {
	return &Store{sql: sqlDB, q: db.New(sqlDB), now: time.Now, watchers: map[string]chan struct{}{}}
}

func (s *Store) stamp() string {
	return s.now().UTC().Format(timeLayout)
}

// Create stores a new review from a normalized tour; agent marks one an agent started, imported one read
// from a tour.json file, whose local paths someone else may have chosen. Verdicts, comments and messages a
// saved tour carries are kept, except from an agent: those are the user's to give.
func (s *Store) Create(ctx context.Context, t model.GuideTour, agent, imported bool) (model.GuideReview, error) {
	id := uuid.NewString()
	now := s.stamp()
	err := s.tx(ctx, id, true, func(q *db.Queries) error {
		if err := q.InsertGuideReview(ctx, db.InsertGuideReviewParams{
			ID: id, Title: t.Title, IntroMd: t.IntroMD, OutroMd: t.OutroMD, Agent: agent, Imported: imported, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := insertStops(ctx, q, id, t.Stops, 0, !agent); err != nil {
			return err
		}
		if agent {
			return nil
		}
		for _, m := range t.Messages {
			kind := KindUserMessage
			if m.Author == "agent" {
				kind = KindAgentMessage
			}
			if _, err := appendEvent(ctx, q, id, m.StopID, kind, map[string]any{"body": m.Body, "imported": true}, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return model.GuideReview{}, err
	}
	return s.Get(ctx, id)
}

func insertStops(ctx context.Context, q *db.Queries, id string, stops []model.GuideStop, from int, keepResults bool) error {
	for i, st := range stops {
		verdict, comment := st.Verdict, st.Comment
		if !keepResults {
			verdict, comment = "", ""
		}
		st.Verdict, st.Comment = "", ""
		spec, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if err := q.InsertGuideStop(ctx, db.InsertGuideStopParams{
			ReviewID: id, ID: st.ID, Position: int64(from + i), Spec: string(spec), Verdict: verdict, Comment: comment,
		}); err != nil {
			return err
		}
	}
	return nil
}

// AddStops inserts an agent's stops after the stop afterID, or at the end when afterID is "". Their
// verdicts and comments are dropped, and a finished review takes no more stops.
func (s *Store) AddStops(ctx context.Context, id string, stops []model.GuideStop, afterID string) (model.GuideReview, error) {
	err := s.tx(ctx, id, false, func(q *db.Queries) error {
		if err := checkOpen(ctx, q, id); err != nil {
			return err
		}
		rows, err := q.ListGuideStops(ctx, id)
		if err != nil {
			return err
		}
		taken, at, err := insertionPoint(rows, afterID)
		if err != nil {
			return err
		}
		if stops, err = NormalizeStops(stops, taken); err != nil {
			return err
		}
		for i, r := range rows[at:] {
			if err := q.SetGuideStopPosition(ctx, db.SetGuideStopPositionParams{Position: int64(at + len(stops) + i), ReviewID: id, ID: r.ID}); err != nil {
				return err
			}
		}
		if err := insertStops(ctx, q, id, stops, at, false); err != nil {
			return err
		}
		ids := make([]string, len(stops))
		for i, st := range stops {
			ids[i] = st.ID
		}
		_, err = appendEvent(ctx, q, id, "", KindStopsAdded, map[string]any{"stop_ids": ids, "after": afterID}, s.stamp())
		return err
	})
	if err != nil {
		return model.GuideReview{}, err
	}
	return s.Get(ctx, id)
}

// checkOpen refuses changes to review id once it is finished.
func checkOpen(ctx context.Context, q *db.Queries, id string) error {
	r, err := q.GetGuideReview(ctx, id)
	if err == nil && r.Status == "finished" {
		return fmt.Errorf("validation: review is finished; start a new review")
	}
	return err
}

// insertionPoint returns the stop IDs in rows and the position just after afterID, or the end when it is "".
func insertionPoint(rows []db.ListGuideStopsRow, afterID string) (map[string]bool, int, error) {
	taken := make(map[string]bool, len(rows))
	at := len(rows)
	for i, r := range rows {
		taken[r.ID] = true
		if r.ID == afterID {
			at = i + 1
		}
	}
	if afterID != "" && !taken[afterID] {
		return nil, 0, fmt.Errorf("%w: stop %q", ErrNotFound, afterID)
	}
	return taken, at, nil
}

// Get returns a review with its stops, conversation and published review links.
func (s *Store) Get(ctx context.Context, id string) (model.GuideReview, error) {
	// One read transaction, so last_seq never runs ahead of the stops it is read with. A plain BEGIN on its
	// own connection: BeginTx takes the write lock (the DSN's _txlock=immediate), which a read needn't wait on.
	conn, err := s.sql.Conn(ctx)
	if err != nil {
		return model.GuideReview{}, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return model.GuideReview{}, err
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") }()
	return get(ctx, db.New(conn), id)
}

func get(ctx context.Context, q *db.Queries, id string) (model.GuideReview, error) {
	r, err := q.GetGuideReview(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return model.GuideReview{}, ErrNotFound
	}
	if err != nil {
		return model.GuideReview{}, err
	}
	out := model.GuideReview{
		ID: r.ID, Title: r.Title, IntroMD: r.IntroMd, OutroMD: r.OutroMd, Status: r.Status, Agent: r.Agent,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Stops: []model.GuideStop{}, Messages: []model.GuideMessage{}, Published: []string{},
	}
	if out.Stops, err = stops(ctx, q, id); err != nil {
		return model.GuideReview{}, err
	}
	log, err := events(ctx, q, id, 0)
	if err != nil {
		return model.GuideReview{}, err
	}
	for _, e := range log {
		out.LastSeq = e.Seq
		switch e.Kind {
		case KindUserMessage, KindAgentMessage:
			var m struct {
				Body     string
				Imported bool
			}
			if err := json.Unmarshal(e.Data, &m); err != nil {
				return model.GuideReview{}, err
			}
			out.Messages = append(out.Messages, model.GuideMessage{
				Seq: e.Seq, StopID: e.StopID, Author: strings.TrimSuffix(e.Kind, "_message"), Body: m.Body, CreatedAt: e.CreatedAt, Imported: m.Imported,
			})
		case KindPublished:
			var p struct{ URLs []string }
			if err := json.Unmarshal(e.Data, &p); err != nil {
				return model.GuideReview{}, err
			}
			out.Published = append(out.Published, p.URLs...)
		}
	}
	return out, nil
}

func stops(ctx context.Context, q *db.Queries, id string) ([]model.GuideStop, error) {
	rows, err := q.ListGuideStops(ctx, id)
	if err != nil {
		return nil, err
	}
	stops := make([]model.GuideStop, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal([]byte(r.Spec), &stops[i]); err != nil {
			return nil, fmt.Errorf("guide: stop %q: %w", r.ID, err)
		}
		stops[i].Verdict, stops[i].Comment = r.Verdict, r.Comment
	}
	return stops, nil
}

// List returns every review, most recently changed first.
func (s *Store) List(ctx context.Context) ([]model.GuideReviewSummary, error) {
	rows, err := s.q.ListGuideReviews(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.GuideReviewSummary, len(rows))
	for i, r := range rows {
		out[i] = model.GuideReviewSummary{
			ID: r.ID, Title: r.Title, Status: r.Status, Agent: r.Agent, Stops: int(r.Stops), Decided: int(r.Decided), UpdatedAt: r.UpdatedAt,
		}
	}
	return out, nil
}

// Delete removes a review and everything recorded on it.
func (s *Store) Delete(ctx context.Context, id string) error {
	if err := s.q.DeleteGuideReview(ctx, id); err != nil {
		return err
	}
	s.changed(id)
	return nil
}

// SetVerdict records the reviewer's verdict and comment on a stop; an unchanged pair logs nothing. A new
// verdict records reviewedSHA, the PR head the reviewer saw ("" when unknown); a comment-only edit keeps
// the head the verdict was given at.
func (s *Store) SetVerdict(ctx context.Context, id, stopID, verdict, comment, reviewedSHA string) error {
	if err := ValidVerdict(verdict); err != nil {
		return err
	}
	return s.saveStop(ctx, id, stopID, comment, func(r db.ListGuideStopsRow) (string, string) {
		if r.Verdict != verdict {
			return verdict, reviewedSHA
		}
		return verdict, r.ReviewedSha
	})
}

// SetComment records the reviewer's comment on a stop, keeping its verdict and the head that was given at:
// another window may have changed the verdict since this one last saw it.
func (s *Store) SetComment(ctx context.Context, id, stopID, comment string) error {
	return s.saveStop(ctx, id, stopID, comment, func(r db.ListGuideStopsRow) (string, string) {
		return r.Verdict, r.ReviewedSha
	})
}

// saveStop stores comment and the verdict and head pick chooses from the stop's row, logging a verdict
// event when either changed.
func (s *Store) saveStop(ctx context.Context, id, stopID, comment string, pick func(db.ListGuideStopsRow) (string, string)) error {
	if err := checkLen("comment", comment, maxMarkdown); err != nil {
		return err
	}
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		rows, err := q.ListGuideStops(ctx, id)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(rows, func(r db.ListGuideStopsRow) bool { return r.ID == stopID })
		if i < 0 {
			return fmt.Errorf("%w: stop %q", ErrNotFound, stopID)
		}
		verdict, sha := pick(rows[i])
		if rows[i].Verdict == verdict && rows[i].Comment == comment {
			return nil
		}
		if _, err := q.SetGuideStopVerdict(ctx, db.SetGuideStopVerdictParams{
			Verdict: verdict, Comment: comment, ReviewedSha: sha, ReviewID: id, ID: stopID,
		}); err != nil {
			return err
		}
		_, err = appendEvent(ctx, q, id, stopID, KindVerdict, map[string]string{"verdict": verdict, "comment": comment}, s.stamp())
		return err
	})
}

// ReviewedSHAs returns, per stop ID, the PR head the reviewer saw when recording its verdict; "" when unknown,
// as for results a shared tour carried.
func (s *Store) ReviewedSHAs(ctx context.Context, id string) (map[string]string, error) {
	return reviewedSHAs(ctx, s.q, id)
}

func reviewedSHAs(ctx context.Context, q *db.Queries, id string) (map[string]string, error) {
	rows, err := q.ListGuideStops(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.ReviewedSha
	}
	return out, nil
}

// Imported reports whether review id was loaded from a tour.json file, whose local paths someone else chose.
func (s *Store) Imported(ctx context.Context, id string) (bool, error) {
	r, err := s.q.GetGuideReview(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return r.Imported, err
}

// AddMessage appends a message from author ("user" or "agent") to a stop's conversation, or the
// review's when stopID is "".
func (s *Store) AddMessage(ctx context.Context, id, stopID, author, body string) (model.GuideMessage, error) {
	kind := map[string]string{"user": KindUserMessage, "agent": KindAgentMessage}[author]
	if kind == "" {
		return model.GuideMessage{}, fmt.Errorf("validation: author %q must be user or agent", author)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return model.GuideMessage{}, errors.New("validation: message is empty")
	}
	if err := checkLen("body", body, maxMarkdown); err != nil {
		return model.GuideMessage{}, err
	}
	now := s.stamp()
	var seq int64
	err := s.tx(ctx, id, false, func(q *db.Queries) error {
		if err := s.checkStop(ctx, q, id, stopID); err != nil {
			return err
		}
		var err error
		seq, err = appendEvent(ctx, q, id, stopID, kind, map[string]string{"body": body}, now)
		return err
	})
	return model.GuideMessage{Seq: seq, StopID: stopID, Author: author, Body: body, CreatedAt: now}, err
}

// AddInlineComments reports diff comments the reviewer left at a stop.
func (s *Store) AddInlineComments(ctx context.Context, id, stopID string, comments []model.GuideInlineComment) error {
	if len(comments) == 0 {
		return nil
	}
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		if err := s.checkStop(ctx, q, id, stopID); err != nil {
			return err
		}
		_, err := appendEvent(ctx, q, id, stopID, KindInlineComments, map[string]any{"comments": comments}, s.stamp())
		return err
	})
}

// Finish marks a review finished and logs the reviewer's verdicts for the agent.
func (s *Store) Finish(ctx context.Context, id string) error {
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		// Another window may have finished it already; the agent has its summary then.
		if r, err := q.GetGuideReview(ctx, id); err != nil || r.Status == "finished" {
			return err
		}
		now := s.stamp()
		if err := q.SetGuideReviewStatus(ctx, db.SetGuideReviewStatusParams{Status: "finished", UpdatedAt: now, ID: id}); err != nil {
			return err
		}
		rows, err := q.ListGuideStops(ctx, id)
		if err != nil {
			return err
		}
		type result struct {
			ID      string `json:"id"`
			Verdict string `json:"verdict"`
			Comment string `json:"comment,omitempty"`
		}
		results := make([]result, len(rows))
		for i, r := range rows {
			results[i] = result{ID: r.ID, Verdict: r.Verdict, Comment: r.Comment}
		}
		_, err = appendEvent(ctx, q, id, "", KindFinished, map[string]any{"stops": results}, now)
		return err
	})
}

// AttachAgent marks that an agent is following the review, so the reviewer can talk to it.
func (s *Store) AttachAgent(ctx context.Context, id string) error {
	r, err := s.q.GetGuideReview(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil || r.Agent {
		return err
	}
	return s.tx(ctx, id, false, func(q *db.Queries) error {
		if r, err := q.GetGuideReview(ctx, id); err != nil || r.Agent {
			return err
		}
		now := s.stamp()
		if err := q.SetGuideReviewAgent(ctx, db.SetGuideReviewAgentParams{UpdatedAt: now, ID: id}); err != nil {
			return err
		}
		// Logged so other windows' Follow sees it: a row update in the millisecond it last saw would slip past.
		_, err := appendEvent(ctx, q, id, "", KindAgentAttached, struct{}{}, now)
		return err
	})
}

// Events returns a review's log entries after seq.
func (s *Store) Events(ctx context.Context, id string, after int64) ([]Event, error) {
	return events(ctx, s.q, id, after)
}

func events(ctx context.Context, q *db.Queries, id string, after int64) ([]Event, error) {
	rows, err := q.ListGuideEvents(ctx, db.ListGuideEventsParams{ReviewID: id, Seq: after})
	if err != nil {
		return nil, err
	}
	out := make([]Event, len(rows))
	for i, r := range rows {
		out[i] = Event{Seq: r.Seq, StopID: r.StopID, Kind: r.Kind, Data: json.RawMessage(r.Data), CreatedAt: r.CreatedAt}
	}
	return out, nil
}

// Wait returns a review's log entries after seq, waiting up to timeout for one to arrive; it
// returns none when the timeout passes first.
func (s *Store) Wait(ctx context.Context, id string, after int64, timeout time.Duration) ([]Event, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		// Watch before reading, so an event logged between the read and the wait still wakes it.
		woke := s.watch(id)
		if _, err := s.q.GetGuideReview(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		events, err := s.Events(ctx, id, after)
		if err != nil {
			return nil, err
		}
		if events = slices.DeleteFunc(events, func(e Event) bool { return e.Kind == KindAgentAttached }); len(events) > 0 {
			return events, nil
		}
		select {
		case <-woke:
		case <-timer.C:
			return []Event{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Export returns a review as a tour; withResults keeps the verdicts, comments and conversation.
func (s *Store) Export(ctx context.Context, id string, withResults bool) (model.GuideTour, error) {
	r, err := s.Get(ctx, id)
	if err != nil {
		return model.GuideTour{}, err
	}
	t := model.GuideTour{Version: TourVersion, Title: r.Title, IntroMD: r.IntroMD, OutroMD: r.OutroMD, Stops: r.Stops}
	if !withResults {
		for i := range t.Stops {
			t.Stops[i].Verdict, t.Stops[i].Comment = "", ""
		}
		return t, nil
	}
	for _, m := range r.Messages {
		// Importing marks every message it carries, so the file needn't.
		m.Seq, m.CreatedAt, m.Imported = 0, "", false
		t.Messages = append(t.Messages, m)
	}
	return t, nil
}

func (s *Store) checkStop(ctx context.Context, q *db.Queries, id, stopID string) error {
	rows, err := q.ListGuideStops(ctx, id)
	if err != nil {
		return err
	}
	if stopID != "" && !slices.ContainsFunc(rows, func(r db.ListGuideStopsRow) bool { return r.ID == stopID }) {
		return fmt.Errorf("%w: stop %q", ErrNotFound, stopID)
	}
	return nil
}

// tx runs fn in a transaction on review id, then bumps its updated_at and wakes its waiters. The
// review must exist beforehand unless create is set, since fn creates it.
func (s *Store) tx(ctx context.Context, id string, create bool, fn func(*db.Queries) error) error {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.q.WithTx(tx)
	if !create {
		if _, err := q.GetGuideReview(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
	}
	if err := fn(q); err != nil {
		return err
	}
	if err := q.TouchGuideReview(ctx, db.TouchGuideReviewParams{UpdatedAt: s.stamp(), ID: id}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.changed(id)
	return nil
}

func appendEvent(ctx context.Context, q *db.Queries, id, stopID, kind string, data any, now string) (int64, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	return q.InsertGuideEvent(ctx, db.InsertGuideEventParams{ReviewID: id, StopID: stopID, Kind: kind, Data: string(b), CreatedAt: now})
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
		// "" is the list changing, maybe by another process deleting a review whose waiters must see it gone.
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

// Follow reports, like its own, the review changes other processes sharing the database make: the
// MCP-serving window's agent, or a reviewer in a --new-window instance. A review added or deleted there
// is reported as id "", the list changing. It returns once it has read where the tables stand, so it
// reports every change made after that, polling every interval in the background until ctx ends.
// Polling continues even when that first read fails.
func (s *Store) Follow(ctx context.Context, every time.Duration) {
	var seen followed
	if err := seen.poll(ctx, s.q, func(string) {}); err != nil {
		// Polling goes on: a database busy at launch mustn't hide other windows' changes all session. The
		// first poll that works then reports every review once.
		logger.L.Warn("guide: can't read where other windows' changes stand yet", "err", err)
	}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			_ = seen.poll(ctx, s.q, s.changed)
		}
	}()
}

// followed is how far Follow has seen the guide tables.
type followed struct {
	seq     int64
	reviews int64
	updated string
	created string
}

// poll reports to changed each review with events or a review row newer than f, and "" when reviews were
// added or deleted, then moves f up to now.
func (f *followed) poll(ctx context.Context, q *db.Queries, changed func(string)) error {
	fp, err := q.GuideReviewFingerprint(ctx)
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	if fp.Updated > f.updated {
		// shortcut: rows touched in the same millisecond as the last one seen are missed; events still cover them.
		rows, err := q.ListGuideReviewsUpdatedAfter(ctx, f.updated)
		if err != nil {
			return err
		}
		for _, id := range rows {
			ids[id] = true
		}
	}
	if err := f.pollEvents(ctx, q, ids); err != nil {
		return err
	}
	// A newer review shows a deletion even when a creation since kept the count.
	if fp.Reviews != f.reviews || fp.Created != f.created {
		ids[""] = true
	}
	f.reviews, f.created, f.updated = fp.Reviews, fp.Created, max(f.updated, fp.Updated)
	for id := range ids {
		changed(id)
	}
	return nil
}

// pollEvents adds to ids each review with events after f's, moving f past them.
func (f *followed) pollEvents(ctx context.Context, q *db.Queries, ids map[string]bool) error {
	events, err := q.ListGuideChangesAfter(ctx, f.seq)
	if err != nil {
		return err
	}
	for _, r := range events {
		f.seq = max(f.seq, r.Seq)
		ids[r.ReviewID] = true
	}
	return nil
}
