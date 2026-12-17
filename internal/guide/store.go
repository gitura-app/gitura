package guide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/logger"
	imodel "app/internal/model"
	"app/models"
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

// timeLayout has a fixed width so timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// Stamp is t as the stores keep it: UTC, to the millisecond FormatStamp writes.
func Stamp(t time.Time) time.Time {
	return t.UTC().Truncate(time.Millisecond)
}

// FormatStamp writes t in the stores' fixed-width layout, which sorts as text.
func FormatStamp(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// ParseStamp reads a timestamp FormatStamp wrote; "" is the zero time.
func ParseStamp(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(timeLayout, s)
}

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

// Store keeps one user's guided reviews and wakes waiters when one changes. Its methods take a context
// carrying the Laravel application (see laravel.App.Context).
type Store struct {
	user int64
	now  func() time.Time

	watchers Watchers
	// OnChange, when set, is called after every change to a review, outside any lock.
	OnChange func(reviewID string)
	// Limits caps the reviews not finished and the size of a tour, or of the stops an agent adds at once.
	Limits Limits
	// OnNotice, when set, is called when an agent starts a review, adds stops or replies, outside any lock.
	OnNotice func(imodel.Notice)
}

// NewStore returns the guided review store of the user with ID user.
func NewStore(user int64) *Store {
	return &Store{user: user, now: time.Now}
}

func (s *Store) reviews() *model.Builder[models.GuideReview] {
	return model.Query[models.GuideReview]().WhereEq("user_id", s.user)
}

func (s *Store) stopsOf(id string) *model.Builder[models.GuideStop] {
	return model.Query[models.GuideStop]().WhereEq("user_id", s.user).WhereEq("review_id", id)
}

func (s *Store) events() *model.Builder[models.GuideEvent] {
	return model.Query[models.GuideEvent]().WhereEq("user_id", s.user)
}

// Create stores a new review from a normalized tour; agent marks one an agent started, imported one read
// from a tour.json file, whose local paths someone else may have chosen. Verdicts, comments and messages a
// saved tour carries are kept, except from an agent: those are the user's to give.
func (s *Store) Create(ctx context.Context, t imodel.GuideTour, agent, imported bool) (imodel.GuideReview, error) {
	if err := s.checkSize("the tour", t); err != nil {
		return imodel.GuideReview{}, err
	}
	id := uuid.NewString()
	now := Stamp(s.now())
	err := s.tx(ctx, id, true, func(ctx context.Context) error {
		if err := s.checkRoom(ctx); err != nil {
			return err
		}
		r := models.GuideReview{
			ID: id, UserID: s.user, Title: t.Title, IntroMD: t.IntroMD, OutroMD: t.OutroMD, Status: "open",
			Agent: agent, Imported: imported, CreatedAt: now, UpdatedAt: now,
		}
		if err := model.Create(ctx, &r); err != nil {
			return err
		}
		if err := s.insertStops(ctx, id, t.Stops, 0, !agent); err != nil {
			return err
		}
		if agent {
			return nil
		}
		return s.keepMessages(ctx, id, t.Messages, now)
	})
	if err != nil {
		return imodel.GuideReview{}, err
	}
	if agent && !imported {
		s.notice(id, t.Title, "An agent started a guided review.")
	}
	return s.Get(ctx, id)
}

// keepMessages logs the conversation a saved tour carries on review id.
func (s *Store) keepMessages(ctx context.Context, id string, msgs []imodel.GuideMessage, now time.Time) error {
	for _, m := range msgs {
		kind := KindUserMessage
		if m.Author == "agent" {
			kind = KindAgentMessage
		}
		if _, err := s.appendEvent(ctx, id, m.StopID, kind, map[string]any{"body": m.Body, "imported": true}, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) insertStops(ctx context.Context, id string, stops []imodel.GuideStop, from int, keepResults bool) error {
	for i, st := range stops {
		verdict, comment := st.Verdict, st.Comment
		if !keepResults {
			verdict, comment = "", ""
		}
		st.Verdict, st.Comment = "", ""
		row := models.GuideStop{
			UserID: s.user, ReviewID: id, StopID: st.ID, Position: from + i, Spec: db.JSON[imodel.GuideStop]{V: st},
			Verdict: verdict, Comment: comment,
		}
		if err := model.Create(ctx, &row); err != nil {
			return err
		}
	}
	return nil
}

// AddStops inserts an agent's stops after the stop afterID, or at the end when afterID is "". Their
// verdicts and comments are dropped, and a finished review takes no more stops.
func (s *Store) AddStops(ctx context.Context, id string, stops []imodel.GuideStop, afterID string) (imodel.GuideReview, error) {
	if err := s.checkSize("this batch of stops", stops); err != nil {
		return imodel.GuideReview{}, err
	}
	err := s.tx(ctx, id, false, func(ctx context.Context) error {
		return s.insertAfter(ctx, id, stops, afterID)
	})
	if err != nil {
		return imodel.GuideReview{}, err
	}
	r, err := s.Get(ctx, id)
	if err == nil {
		s.notice(id, r.Title, stopsAdded(len(stops)))
	}
	return r, err
}

func stopsAdded(n int) string {
	if n == 1 {
		return "An agent added a stop."
	}
	return fmt.Sprintf("An agent added %d stops.", n)
}

// notice reports what an agent did on review id, titled title.
func (s *Store) notice(id, title, body string) {
	if s.OnNotice != nil {
		s.OnNotice(imodel.Notice{Kind: imodel.NoticeReview, Title: title, Body: body, ID: id})
	}
}

// insertAfter inserts stops into open review id after the stop afterID, moving the stops behind them along.
func (s *Store) insertAfter(ctx context.Context, id string, stops []imodel.GuideStop, afterID string) error {
	if err := s.checkOpen(ctx, id); err != nil {
		return err
	}
	rows, err := s.stopRows(ctx, id)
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
		if _, err := s.stopsOf(id).WhereEq("stop_id", r.StopID).Update(ctx, db.Values{"position": at + len(stops) + i}); err != nil {
			return err
		}
	}
	if err := s.insertStops(ctx, id, stops, at, false); err != nil {
		return err
	}
	ids := make([]string, len(stops))
	for i, st := range stops {
		ids[i] = st.ID
	}
	_, err = s.appendEvent(ctx, id, "", KindStopsAdded, map[string]any{"stop_ids": ids, "after": afterID}, Stamp(s.now()))
	return err
}

// checkRoom refuses a new review when the user has as many open ones as the limit allows.
func (s *Store) checkRoom(ctx context.Context) error {
	open, err := s.reviews().WhereNe("status", "finished").Count(ctx)
	if err != nil {
		return err
	}
	return s.Limits.CheckOpen(open, "guided reviews that aren't finished", "Finish or delete some first.")
}

// checkSize refuses v, name, when its JSON is larger than the limit.
func (s *Store) checkSize(name string, v any) error {
	if s.Limits.Bytes == 0 {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Limits.CheckBytes(name, len(b))
}

// checkOpen refuses changes to review id once it is finished.
func (s *Store) checkOpen(ctx context.Context, id string) error {
	r, err := s.review(ctx, id)
	if err == nil && r.Status == "finished" {
		return fmt.Errorf("validation: review is finished; start a new review")
	}
	return err
}

// insertionPoint returns the stop IDs in rows and the position just after afterID, or the end when it is "".
func insertionPoint(rows []models.GuideStop, afterID string) (map[string]bool, int, error) {
	taken := make(map[string]bool, len(rows))
	at := len(rows)
	for i, r := range rows {
		taken[r.StopID] = true
		if r.StopID == afterID {
			at = i + 1
		}
	}
	if afterID != "" && !taken[afterID] {
		return nil, 0, fmt.Errorf("%w: stop %q", ErrNotFound, afterID)
	}
	return taken, at, nil
}

func (s *Store) review(ctx context.Context, id string) (models.GuideReview, error) {
	r, err := s.reviews().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return r, ErrNotFound
	}
	return r, err
}

func (s *Store) stopRows(ctx context.Context, id string) ([]models.GuideStop, error) {
	return s.stopsOf(id).OrderBy("position").Get(ctx)
}

// Get returns a review with its stops, conversation and published review links.
func (s *Store) Get(ctx context.Context, id string) (imodel.GuideReview, error) {
	// The log is read first, so last_seq never runs ahead of the review and stops read after it: every write
	// commits its row changes with its event.
	log, err := s.Events(ctx, id, 0)
	if err != nil {
		return imodel.GuideReview{}, err
	}
	r, err := s.review(ctx, id)
	if err != nil {
		return imodel.GuideReview{}, err
	}
	out := imodel.GuideReview{
		ID: r.ID, Title: r.Title, IntroMD: r.IntroMD, OutroMD: r.OutroMD, Status: r.Status, Agent: r.Agent, Imported: r.Imported,
		CreatedAt: FormatStamp(r.CreatedAt), UpdatedAt: FormatStamp(r.UpdatedAt),
		Stops: []imodel.GuideStop{}, Messages: []imodel.GuideMessage{}, Published: []string{},
	}
	if out.Stops, err = s.stops(ctx, id); err != nil {
		return imodel.GuideReview{}, err
	}
	for _, e := range log {
		out.LastSeq = e.Seq
		if err := addLogged(&out, e); err != nil {
			return imodel.GuideReview{}, err
		}
	}
	return out, nil
}

// addLogged adds what e records to r's conversation or published links.
func addLogged(r *imodel.GuideReview, e Event) error {
	switch e.Kind {
	case KindUserMessage, KindAgentMessage:
		var m struct {
			Body     string
			Imported bool
		}
		if err := json.Unmarshal(e.Data, &m); err != nil {
			return err
		}
		r.Messages = append(r.Messages, imodel.GuideMessage{
			Seq: e.Seq, StopID: e.StopID, Author: strings.TrimSuffix(e.Kind, "_message"), Body: m.Body, CreatedAt: e.CreatedAt, Imported: m.Imported,
		})
	case KindPublished:
		var p struct{ URLs []string }
		if err := json.Unmarshal(e.Data, &p); err != nil {
			return err
		}
		r.Published = append(r.Published, p.URLs...)
	}
	return nil
}

func (s *Store) stops(ctx context.Context, id string) ([]imodel.GuideStop, error) {
	rows, err := s.stopRows(ctx, id)
	if err != nil {
		return nil, err
	}
	stops := make([]imodel.GuideStop, len(rows))
	for i, r := range rows {
		stops[i] = r.Spec.V
		stops[i].Verdict, stops[i].Comment = r.Verdict, r.Comment
	}
	return stops, nil
}

// stopCount is how many stops a review has, and how many of them have a verdict.
type stopCount struct {
	ReviewID string
	Stops    int
	Decided  int
}

// List returns every review, most recently changed first.
func (s *Store) List(ctx context.Context) ([]imodel.GuideReviewSummary, error) {
	rows, err := s.reviews().OrderByDesc("updated_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := db.Table("guide_stops").
		Select("review_id").
		SelectRaw("count(*) as stops").
		SelectRaw("count(case when verdict <> '' then 1 end) as decided").
		WhereEq("user_id", s.user).
		GroupBy("review_id").
		Get[stopCount](ctx)
	if err != nil {
		return nil, err
	}
	byReview := make(map[string]stopCount, len(counts))
	for _, c := range counts {
		byReview[c.ReviewID] = c
	}
	out := make([]imodel.GuideReviewSummary, len(rows))
	for i, r := range rows {
		c := byReview[r.ID]
		out[i] = imodel.GuideReviewSummary{
			ID: r.ID, Title: r.Title, Status: r.Status, Agent: r.Agent, Stops: c.Stops, Decided: c.Decided, UpdatedAt: FormatStamp(r.UpdatedAt),
		}
	}
	return out, nil
}

// Delete removes a review and everything recorded on it.
func (s *Store) Delete(ctx context.Context, id string) error {
	if _, err := s.reviews().WhereEq("id", id).Delete(ctx); err != nil {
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
	return s.saveStop(ctx, id, stopID, comment, func(r models.GuideStop) (string, string) {
		if r.Verdict != verdict {
			return verdict, reviewedSHA
		}
		return verdict, r.ReviewedSHA
	})
}

// SetComment records the reviewer's comment on a stop, keeping its verdict and the head that was given at:
// another window may have changed the verdict since this one last saw it.
func (s *Store) SetComment(ctx context.Context, id, stopID, comment string) error {
	return s.saveStop(ctx, id, stopID, comment, func(r models.GuideStop) (string, string) {
		return r.Verdict, r.ReviewedSHA
	})
}

// saveStop stores comment and the verdict and head pick chooses from the stop's row, logging a verdict
// event when either changed.
func (s *Store) saveStop(ctx context.Context, id, stopID, comment string, pick func(models.GuideStop) (string, string)) error {
	if err := CheckLen("comment", comment, maxMarkdown); err != nil {
		return err
	}
	return s.tx(ctx, id, false, func(ctx context.Context) error {
		r, err := s.stopsOf(id).WhereEq("stop_id", stopID).First(ctx)
		if db.IsNotFound(err) {
			return fmt.Errorf("%w: stop %q", ErrNotFound, stopID)
		}
		if err != nil {
			return err
		}
		verdict, sha := pick(r)
		if r.Verdict == verdict && r.Comment == comment {
			return nil
		}
		if _, err := s.stopsOf(id).WhereEq("stop_id", stopID).Update(ctx, db.Values{
			"verdict": verdict, "comment": comment, "reviewed_sha": sha,
		}); err != nil {
			return err
		}
		_, err = s.appendEvent(ctx, id, stopID, KindVerdict, map[string]string{"verdict": verdict, "comment": comment}, Stamp(s.now()))
		return err
	})
}

// ReviewedSHAs returns, per stop ID, the PR head the reviewer saw when recording its verdict; "" when unknown,
// as for results a shared tour carried.
func (s *Store) ReviewedSHAs(ctx context.Context, id string) (map[string]string, error) {
	rows, err := s.stopRows(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.StopID] = r.ReviewedSHA
	}
	return out, nil
}

// Imported reports whether review id was loaded from a tour.json file, whose local paths someone else chose.
func (s *Store) Imported(ctx context.Context, id string) (bool, error) {
	r, err := s.review(ctx, id)
	return r.Imported, err
}

// AddMessage appends a message from author ("user" or "agent") to a stop's conversation, or the
// review's when stopID is "".
func (s *Store) AddMessage(ctx context.Context, id, stopID, author, body string) (imodel.GuideMessage, error) {
	kind := map[string]string{"user": KindUserMessage, "agent": KindAgentMessage}[author]
	if kind == "" {
		return imodel.GuideMessage{}, fmt.Errorf("validation: author %q must be user or agent", author)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return imodel.GuideMessage{}, errors.New("validation: message is empty")
	}
	if err := CheckLen("body", body, maxMarkdown); err != nil {
		return imodel.GuideMessage{}, err
	}
	now := Stamp(s.now())
	var seq int64
	err := s.tx(ctx, id, false, func(ctx context.Context) error {
		if err := s.checkStop(ctx, id, stopID); err != nil {
			return err
		}
		var err error
		seq, err = s.appendEvent(ctx, id, stopID, kind, map[string]string{"body": body}, now)
		return err
	})
	if err == nil && author == "agent" {
		if r, rerr := s.review(ctx, id); rerr != nil {
			logger.L.Warn("guide: no notification for an agent's reply", "review", id, "err", rerr)
		} else {
			s.notice(id, r.Title, imodel.Excerpt(body))
		}
	}
	return imodel.GuideMessage{Seq: seq, StopID: stopID, Author: author, Body: body, CreatedAt: FormatStamp(now)}, err
}

// AddInlineComments reports diff comments the reviewer left at a stop.
func (s *Store) AddInlineComments(ctx context.Context, id, stopID string, comments []imodel.GuideInlineComment) error {
	if len(comments) == 0 {
		return nil
	}
	return s.tx(ctx, id, false, func(ctx context.Context) error {
		if err := s.checkStop(ctx, id, stopID); err != nil {
			return err
		}
		_, err := s.appendEvent(ctx, id, stopID, KindInlineComments, map[string]any{"comments": comments}, Stamp(s.now()))
		return err
	})
}

// Finish marks a review finished and logs the reviewer's verdicts for the agent.
func (s *Store) Finish(ctx context.Context, id string) error {
	return s.tx(ctx, id, false, func(ctx context.Context) error {
		// Another window may have finished it already; the agent has its summary then.
		if r, err := s.review(ctx, id); err != nil || r.Status == "finished" {
			return err
		}
		now := Stamp(s.now())
		if _, err := s.reviews().WhereEq("id", id).Update(ctx, db.Values{"status": "finished", "updated_at": now}); err != nil {
			return err
		}
		rows, err := s.stopRows(ctx, id)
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
			results[i] = result{ID: r.StopID, Verdict: r.Verdict, Comment: r.Comment}
		}
		_, err = s.appendEvent(ctx, id, "", KindFinished, map[string]any{"stops": results}, now)
		return err
	})
}

// AttachAgent marks that an agent is following the review, so the reviewer can talk to it.
func (s *Store) AttachAgent(ctx context.Context, id string) error {
	r, err := s.review(ctx, id)
	if err != nil || r.Agent {
		return err
	}
	return s.tx(ctx, id, false, func(ctx context.Context) error {
		if r, err := s.review(ctx, id); err != nil || r.Agent {
			return err
		}
		now := Stamp(s.now())
		if _, err := s.reviews().WhereEq("id", id).Update(ctx, db.Values{"agent": true, "updated_at": now}); err != nil {
			return err
		}
		// Logged so other windows' Follow sees it: a row update in the millisecond it last saw would slip past.
		_, err := s.appendEvent(ctx, id, "", KindAgentAttached, struct{}{}, now)
		return err
	})
}

// Events returns a review's log entries after seq.
func (s *Store) Events(ctx context.Context, id string, after int64) ([]Event, error) {
	rows, err := s.events().WhereEq("review_id", id).WhereGt("id", after).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Event, len(rows))
	for i, r := range rows {
		out[i] = Event{Seq: r.ID, StopID: r.StopID, Kind: r.Kind, Data: r.Data.V, CreatedAt: FormatStamp(r.CreatedAt)}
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
		woke := s.watchers.Watch(id)
		if _, err := s.review(ctx, id); err != nil {
			return nil, err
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
func (s *Store) Export(ctx context.Context, id string, withResults bool) (imodel.GuideTour, error) {
	r, err := s.Get(ctx, id)
	if err != nil {
		return imodel.GuideTour{}, err
	}
	t := imodel.GuideTour{Version: TourVersion, Title: r.Title, IntroMD: r.IntroMD, OutroMD: r.OutroMD, Stops: r.Stops}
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

func (s *Store) checkStop(ctx context.Context, id, stopID string) error {
	if stopID == "" {
		return nil
	}
	ok, err := s.stopsOf(id).WhereEq("stop_id", stopID).Exists(ctx)
	if err == nil && !ok {
		return fmt.Errorf("%w: stop %q", ErrNotFound, stopID)
	}
	return err
}

// tx runs fn in a transaction on review id, then bumps its updated_at and wakes its waiters. The
// review must exist beforehand unless create is set, since fn creates it.
func (s *Store) tx(ctx context.Context, id string, create bool, fn func(context.Context) error) error {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if !create {
			if err := s.lock(ctx, id); err != nil {
				return err
			}
		}
		if err := fn(ctx); err != nil {
			return err
		}
		return s.touch(ctx, id)
	})
	if err != nil {
		return err
	}
	s.changed(id)
	return nil
}

// lock takes review id's row lock for the rest of the transaction.
// Write transactions take it first: a write logs an event and then updates the row, and on MySQL the event's
// foreign-key check takes a shared lock on the row, which two writers deadlock upgrading.
func (s *Store) lock(ctx context.Context, id string) error {
	_, err := s.reviews().WhereEq("id", id).LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return ErrNotFound
	}
	return err
}

func (s *Store) touch(ctx context.Context, id string) error {
	_, err := s.reviews().WhereEq("id", id).Update(ctx, db.Values{"updated_at": Stamp(s.now())})
	return err
}

func (s *Store) appendEvent(ctx context.Context, id, stopID, kind string, data any, now time.Time) (int64, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	e := models.GuideEvent{UserID: s.user, ReviewID: id, StopID: stopID, Kind: kind, Data: db.JSON[json.RawMessage]{V: b}, CreatedAt: now}
	if err := model.Create(ctx, &e); err != nil {
		return 0, err
	}
	return e.ID, nil
}

func (s *Store) changed(id string) {
	s.watchers.Wake(id)
	if s.OnChange != nil {
		s.OnChange(id)
	}
}

// Watchers wakes the waiters on an ID when it changes. The zero value is ready to use.
type Watchers struct {
	mu sync.Mutex
	m  map[string]chan struct{}
}

// Watch returns a channel closed at the next Wake of id or of "".
func (w *Watchers) Watch(id string) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.m == nil {
		w.m = map[string]chan struct{}{}
	}
	c, ok := w.m[id]
	if !ok {
		c = make(chan struct{})
		w.m[id] = c
	}
	return c
}

// Wake wakes the waiters on id, or every waiter when id is "": the list changing, maybe by another process
// deleting an entry whose waiters must see it gone.
func (w *Watchers) Wake(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for k, c := range w.m {
		if id == "" || k == id {
			close(c)
			delete(w.m, k)
		}
	}
}
