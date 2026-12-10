package guide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/db"

	"app/internal/model"
	"app/internal/testdb"
)

// testEnv is a test's migrated database and the user whose rows its stores keep.
type testEnv struct {
	ctx  context.Context
	user int64
}

// testEnvs holds each test's testEnv.
var testEnvs sync.Map

func envOf(t *testing.T) testEnv {
	t.Helper()
	if e, ok := testEnvs.Load(t); ok {
		return e.(testEnv)
	}
	ctx, user := testdb.Context(t)
	e := testEnv{ctx: ctx, user: user}
	testEnvs.Store(t, e)
	t.Cleanup(func() { testEnvs.Delete(t) })
	return e
}

// testCtx returns the context carrying t's database.
func testCtx(t *testing.T) context.Context {
	t.Helper()
	return envOf(t).ctx
}

// newTestStore returns a store on t's database; each one stands for another window or process sharing it.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(envOf(t).user)
}

func testTour(t *testing.T, ids ...string) model.GuideTour {
	t.Helper()
	tour := model.GuideTour{Title: "Stack", IntroMD: "intro"}
	for _, id := range ids {
		tour.Stops = append(tour.Stops, model.GuideStop{ID: id, Title: id, PR: "acme/api#1"})
	}
	tour, err := NormalizeTour(tour)
	require.NoError(t, err)
	return tour
}

func stopIDs(r model.GuideReview) []string {
	ids := make([]string, len(r.Stops))
	for i, s := range r.Stops {
		ids[i] = s.ID
	}
	return ids
}

func TestStoreCreate_NewTour_StoresStopsInOrder(t *testing.T) {
	s := newTestStore(t)
	r, err := s.Create(testCtx(t), testTour(t, "a", "b", "c"), true, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, stopIDs(r))
	assert.Equal(t, "open", r.Status)
	assert.True(t, r.Agent)
	assert.Equal(t, "intro", r.IntroMD)

	list, err := s.List(testCtx(t))
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, 3, list[0].Stops)
}

func TestStoreCreate_TourWithResults_KeepsVerdictsAndMessages(t *testing.T) {
	s := newTestStore(t)
	tour := testTour(t, "a")
	tour.Stops[0].Verdict, tour.Stops[0].Comment = "approve", "fine"
	tour.Messages = []model.GuideMessage{{StopID: "a", Author: "agent", Body: "hi"}}
	r, err := s.Create(testCtx(t), tour, false, true)
	require.NoError(t, err)
	assert.Equal(t, "approve", r.Stops[0].Verdict)
	require.Len(t, r.Messages, 1)
	assert.Equal(t, "agent", r.Messages[0].Author)
	assert.True(t, r.Messages[0].Imported, "a shared tour's conversation is history")
	shas, err := s.ReviewedSHAs(testCtx(t), r.ID)
	require.NoError(t, err)
	assert.Empty(t, shas["a"], "a carried verdict was seen at no known head")

	m, err := s.AddMessage(testCtx(t), r.ID, "a", "user", "and now?")
	require.NoError(t, err)
	got, err := s.Get(testCtx(t), r.ID)
	require.NoError(t, err)
	assert.False(t, got.Messages[1].Imported, m.Body)
	exported, err := s.Export(testCtx(t), r.ID, true)
	require.NoError(t, err)
	assert.False(t, exported.Messages[0].Imported)
}

func TestStoreAddStops_AfterStop_InsertsInPlace(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a", "c"), true, false)
	require.NoError(t, err)
	r, err = s.AddStops(ctx, r.ID, []model.GuideStop{{ID: "b", Title: "b", PR: "acme/api#2"}}, "a")
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, stopIDs(r))

	_, err = s.AddStops(ctx, r.ID, []model.GuideStop{{ID: "a", Title: "a", PR: "acme/api#2"}}, "")
	assert.ErrorContains(t, err, "used twice")
	_, err = s.AddStops(ctx, r.ID, []model.GuideStop{{ID: "d", Title: "d", PR: "acme/api#2"}}, "zz")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStoreCreate_ByAgent_DropsResults(t *testing.T) {
	s := newTestStore(t)
	tour := testTour(t, "a")
	tour.Stops[0].Verdict, tour.Stops[0].Comment = "approve", "fine"
	tour.Messages = []model.GuideMessage{{StopID: "a", Author: "user", Body: "ship it"}}
	r, err := s.Create(testCtx(t), tour, true, false)
	require.NoError(t, err)
	assert.Empty(t, r.Stops[0].Verdict)
	assert.Empty(t, r.Stops[0].Comment)
	assert.Empty(t, r.Messages)
}

func TestStoreAddStops_WithVerdict_DropsIt(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	r, err = s.AddStops(ctx, r.ID, []model.GuideStop{{ID: "b", Title: "b", PR: "acme/api#2", Verdict: "approve", Comment: "ok"}}, "")
	require.NoError(t, err)
	assert.Empty(t, r.Stops[1].Verdict)
	assert.Empty(t, r.Stops[1].Comment)
}

func TestStoreAddStops_FinishedReview_ReturnsValidationError(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	require.NoError(t, s.Finish(ctx, r.ID))
	_, err = s.AddStops(ctx, r.ID, []model.GuideStop{{ID: "b", Title: "b", PR: "acme/api#2"}}, "")
	assert.ErrorContains(t, err, "validation: review is finished")
}

func TestStore_ConcurrentWrites_AllSucceed(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 100 {
			errs <- s.SetVerdict(ctx, r.ID, "a", "comment", fmt.Sprint(i), "")
		}
	}()
	go func() {
		defer wg.Done()
		for i := range 100 {
			_, err := s.AddMessage(ctx, r.ID, "a", "user", fmt.Sprint(i))
			errs <- err
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
}

func TestStoreSetVerdict_Changed_LogsOneEvent(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)

	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "request_changes", "nit", ""))
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "request_changes", "nit", ""))
	events, err := s.Events(ctx, r.ID, 0)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, KindVerdict, events[0].Kind)
	assert.JSONEq(t, `{"verdict":"request_changes","comment":"nit"}`, string(events[0].Data))

	assert.ErrorIs(t, s.SetVerdict(ctx, r.ID, "zz", "approve", "", ""), ErrNotFound)
	assert.Error(t, s.SetVerdict(ctx, r.ID, "a", "lgtm", "", ""))
	assert.ErrorIs(t, s.SetVerdict(ctx, "missing", "a", "approve", "", ""), ErrNotFound)
}

func TestStoreSetVerdict_CommentOnly_KeepsTheVerdictsHead(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	shaOf := func() string {
		shas, err := s.ReviewedSHAs(ctx, r.ID)
		require.NoError(t, err)
		return shas["a"]
	}

	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "ok", "sha1"))
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "ok", "sha2"))
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "ok, edited", "sha2"))
	assert.Equal(t, "sha1", shaOf(), "the approval was given at sha1; a later comment edit doesn't move it")

	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "comment", "ok, edited", "sha2"))
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "ok, edited", "sha2"))
	assert.Equal(t, "sha2", shaOf(), "choosing the verdict again records the head seen now")
}

func TestStoreWait_EventArrives_ReturnsIt(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)

	go func() {
		time.Sleep(20 * time.Millisecond)
		_, _ = s.AddMessage(ctx, r.ID, "a", "user", "why?")
	}()
	events, err := s.Wait(ctx, r.ID, 0, 5*time.Second)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, KindUserMessage, events[0].Kind)

	events, err = s.Wait(ctx, r.ID, events[0].Seq, 10*time.Millisecond)
	require.NoError(t, err)
	assert.Empty(t, events)
}

func TestStoreWait_ReviewDeleted_ReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)

	go func() {
		time.Sleep(20 * time.Millisecond)
		_ = s.Delete(ctx, r.ID)
	}()
	_, err = s.Wait(ctx, r.ID, r.LastSeq, 5*time.Second)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStoreFinish_WithVerdicts_LogsSummary(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a", "b"), true, false)
	require.NoError(t, err)
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "", ""))
	require.NoError(t, s.Finish(ctx, r.ID))
	require.NoError(t, s.CompletePost(ctx, r.ID, "acme/api#1", "", "https://github.com/acme/api/pull/1#pullrequestreview-1"))

	got, err := s.Get(ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "finished", got.Status)
	assert.Len(t, got.Published, 1)
	events, err := s.Events(ctx, r.ID, 0)
	require.NoError(t, err)
	var summary struct {
		Stops []struct{ ID, Verdict string }
	}
	require.NoError(t, json.Unmarshal(events[1].Data, &summary))
	assert.Equal(t, "approve", summary.Stops[0].Verdict)
	assert.Equal(t, "", summary.Stops[1].Verdict)
}

func TestStoreFinish_AlreadyFinished_LogsNothing(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	require.NoError(t, s.Finish(ctx, r.ID))
	require.NoError(t, s.Finish(ctx, r.ID), "another window finishing it too")
	events, err := s.Events(ctx, r.ID, 0)
	require.NoError(t, err)
	assert.Len(t, events, 1, "one finished event")
}

func TestStoreGet_WhileAnotherConnectionWrites_DoesNotWait(t *testing.T) {
	ctx := testCtx(t)
	reader := newTestStore(t)
	r, err := reader.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	errRollback := errors.New("roll back")
	held, release, written := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		written <- db.Transaction(ctx, func(ctx context.Context) error {
			if _, err := db.Exec(ctx, "UPDATE guide_reviews SET title = 'mid-write' WHERE id = ?", r.ID); err != nil {
				return err
			}
			close(held)
			<-release
			return errRollback
		})
	}()
	select {
	case <-held:
	case err := <-written:
		t.Fatal(err)
	}
	defer func() {
		close(release)
		assert.ErrorIs(t, <-written, errRollback)
	}()

	done := make(chan error, 1)
	go func() {
		got, err := reader.Get(ctx, r.ID)
		if err == nil && got.Title != "Stack" {
			err = errors.New("read an uncommitted write")
		}
		done <- err
	}()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("Get waited on another connection's write transaction")
	}
}

func TestStoreExport_WithAndWithoutResults_ParsesBack(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "ok", ""))
	_, err = s.AddMessage(ctx, r.ID, "a", "agent", "see line 3")
	require.NoError(t, err)

	bare, err := s.Export(ctx, r.ID, false)
	require.NoError(t, err)
	assert.Empty(t, bare.Stops[0].Verdict)
	assert.Empty(t, bare.Messages)

	full, err := s.Export(ctx, r.ID, true)
	require.NoError(t, err)
	b, err := MarshalTour(full)
	require.NoError(t, err)
	back, err := ParseTour(b)
	require.NoError(t, err)
	assert.Equal(t, "approve", back.Stops[0].Verdict)
	assert.Equal(t, "see line 3", back.Messages[0].Body)
}

func TestStoreDelete_Review_RemovesEverything(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r, err := s.Create(ctx, testTour(t, "a"), false, true)
	require.NoError(t, err)
	require.NoError(t, s.Delete(ctx, r.ID))
	_, err = s.Get(ctx, r.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStoreFollow_ChangeFromAnotherProcess_WakesWaitAndReports(t *testing.T) {
	ctx, cancel := context.WithCancel(testCtx(t))
	defer cancel()
	writer, follower := newTestStore(t), newTestStore(t)
	r, err := writer.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	reported := make(chan string, 4)
	follower.OnChange = func(id string) { reported <- id }
	follower.Follow(ctx, 10*time.Millisecond)

	waited := make(chan []Event, 1)
	go func() {
		events, _ := follower.Wait(ctx, r.ID, 0, 5*time.Second)
		waited <- events
	}()
	time.Sleep(30 * time.Millisecond)
	_, err = writer.AddMessage(ctx, r.ID, "a", "agent", "hello")
	require.NoError(t, err)

	select {
	case events := <-waited:
		require.Len(t, events, 1)
	case <-time.After(3 * time.Second):
		t.Fatal("Wait did not wake on the other process's message")
	}
	select {
	case id := <-reported:
		assert.Equal(t, r.ID, id)
	case <-time.After(3 * time.Second):
		t.Fatal("the other process's message was not reported")
	}
}

func TestStoreFollow_AttachOrDeleteElsewhere_Reports(t *testing.T) {
	ctx, cancel := context.WithCancel(testCtx(t))
	defer cancel()
	writer, follower := newTestStore(t), newTestStore(t)
	at := time.Now()
	writer.now = func() time.Time { return at }
	r, err := writer.Create(ctx, testTour(t, "a"), false, true)
	require.NoError(t, err)
	reported := make(chan string, 8)
	follower.OnChange = func(id string) { reported <- id }
	follower.Follow(ctx, 10*time.Millisecond)
	next := func() string {
		select {
		case id := <-reported:
			return id
		case <-time.After(3 * time.Second):
			t.Fatal("no change reported")
			return ""
		}
	}

	require.NoError(t, writer.AttachAgent(ctx, r.ID))
	assert.Equal(t, r.ID, next(), "the other window must show the message box, even within the millisecond it last saw")
	events, err := writer.Wait(ctx, r.ID, 0, 10*time.Millisecond)
	require.NoError(t, err)
	assert.Empty(t, events, "agents aren't told of their own attaching")

	waited := make(chan error, 1)
	go func() {
		_, err := follower.Wait(ctx, r.ID, 0, time.Minute)
		waited <- err
	}()
	time.Sleep(30 * time.Millisecond) // let Wait start waiting, so the delete wakes it rather than precedes it
	require.NoError(t, writer.Delete(ctx, r.ID))
	assert.Equal(t, "", next(), "a deleted review changes the list")
	select {
	case err := <-waited:
		assert.ErrorIs(t, err, ErrNotFound)
	case <-time.After(3 * time.Second):
		t.Fatal("a waiter on a review deleted elsewhere kept waiting")
	}
}

func TestFollowedPoll_DeleteAndCreateBetweenPolls_ReportsList(t *testing.T) {
	ctx := testCtx(t)
	s := newTestStore(t)
	at := time.Now()
	s.now = func() time.Time { return at }
	r, err := s.Create(ctx, testTour(t, "a"), false, true)
	require.NoError(t, err)
	var seen followed
	require.NoError(t, seen.poll(ctx, guideTables(s), func(string) {}))

	require.NoError(t, s.Delete(ctx, r.ID))
	_, err = s.Create(ctx, testTour(t, "b"), false, true)
	require.NoError(t, err)
	var reported []string
	require.NoError(t, seen.poll(ctx, guideTables(s), func(id string) { reported = append(reported, id) }))
	assert.Contains(t, reported, "", "the same count and timestamps hide the deletion; waiters on it must still wake")
}

func TestStorePost_ClaimAcrossProcessesAndRestarts(t *testing.T) {
	ctx := testCtx(t)
	one, two := newTestStore(t), newTestStore(t)
	r, err := one.Create(ctx, testTour(t, "a"), false, true)
	require.NoError(t, err)
	require.NoError(t, one.SetVerdict(ctx, r.ID, "a", "approve", "", "h1"))

	token, prior, unknown, err := one.ClaimPost(ctx, r.ID, "Acme/API#1")
	require.NoError(t, err)
	assert.Empty(t, prior)
	assert.False(t, unknown)
	_, _, _, err = two.ClaimPost(ctx, r.ID, "acme/api#1")
	assert.ErrorContains(t, err, "in progress", "another window is sending to this PR")

	sent := PostAttempt{StartedAt: time.Now().UTC().Truncate(time.Millisecond), Event: "APPROVE", Body: "lgtm", CommitID: "h1"}
	require.NoError(t, one.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "APPROVE", sent))
	require.NoError(t, one.EndPost(ctx, r.ID, "acme/api#1", token, false))

	token, prior, unknown, err = newTestStore(t).ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err)
	require.Len(t, prior, 1, "an uncertain attempt survives a restart")
	assert.False(t, unknown, "a definite failure leaves nothing unknown")
	assert.True(t, sent.StartedAt.Equal(prior[0].StartedAt))
	assert.Equal(t, "lgtm", prior[0].Body)

	later := func(d time.Duration) func() time.Time { return func() time.Time { return time.Now().Add(d) } }
	two.now = later(PostClaimTTL + time.Minute)
	taken, _, unknown, err := two.ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err, "a claim left by a window that quit expires")
	assert.False(t, unknown, "a window that quit before sending can't have posted")
	assert.ErrorContains(t, one.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "APPROVE", sent), "conflict:",
		"the window whose claim expired must not send once another took it over")
	assert.ErrorContains(t, one.EndPost(ctx, r.ID, "acme/api#1", token, false), "conflict:")

	require.NoError(t, two.AddPostAttempt(ctx, r.ID, "acme/api#1", taken, "APPROVE", sent))
	one.now = later(2*PostClaimTTL + time.Minute)
	token, _, unknown, err = one.ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err)
	assert.True(t, unknown, "a window that quit mid-send may have posted")

	url := "https://github.com/acme/api/pull/1#pullrequestreview-1"
	require.NoError(t, one.CompletePost(ctx, r.ID, "acme/api#1", token, url))
	_, _, _, err = two.ClaimPost(ctx, r.ID, "acme/api#1")
	assert.ErrorContains(t, err, "already posted")
	assert.ErrorContains(t, one.EndPost(ctx, r.ID, "acme/api#1", token, false), "conflict:", "a posted claim is over")
	got, err := two.Get(ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{url}, got.Published, "the post and its published event land together")
}

func TestStorePost_UnknownOutcome_StaysUntilAPostIsConfirmed(t *testing.T) {
	ctx := testCtx(t)
	s := newTestStore(t)
	r, err := s.Create(ctx, testTour(t, "a"), false, true)
	require.NoError(t, err)
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "", "h1"))
	attempt := PostAttempt{StartedAt: time.Now(), Event: "APPROVE", CommitID: "h1"}
	token, _, _, err := s.ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err)
	require.NoError(t, s.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "APPROVE", attempt))
	require.NoError(t, s.EndPost(ctx, r.ID, "acme/api#1", token, true))

	token, _, unknown, err := s.ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err)
	assert.True(t, unknown, "a send with no answer stays unknown for the next claim")
	require.NoError(t, s.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "APPROVE", attempt))
	require.NoError(t, s.EndPost(ctx, r.ID, "acme/api#1", token, false))

	token, _, unknown, err = s.ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err)
	assert.True(t, unknown, "a later definite failure doesn't settle whether the first one posted")
	require.NoError(t, s.CompletePost(ctx, r.ID, "acme/api#1", token, "https://github.com/acme/api/pull/1#pullrequestreview-1"))
	_, _, _, err = s.ClaimPost(ctx, r.ID, "acme/api#1")
	assert.ErrorContains(t, err, "already posted")
}

func TestStorePost_VerdictChangedAfterTheCheck_RefusesTheAttempt(t *testing.T) {
	ctx := testCtx(t)
	s := newTestStore(t)
	r, err := s.Create(ctx, testTour(t, "a", "b"), false, true)
	require.NoError(t, err)
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "approve", "", "h1"))
	token, _, _, err := s.ClaimPost(ctx, r.ID, "acme/api#1")
	require.NoError(t, err)
	sent := PostAttempt{StartedAt: time.Now(), Event: "APPROVE", CommitID: "h1"}

	require.NoError(t, s.SetVerdict(ctx, r.ID, "b", "request_changes", "missing index", "h1"))
	assert.ErrorContains(t, s.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "APPROVE", sent), "changed; review the summary again",
		"another window's request_changes after the check must stop the approval")
	assert.ErrorContains(t, s.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "REQUEST_CHANGES", PostAttempt{CommitID: "h2"}), "changed since your verdict")
	require.NoError(t, s.AddPostAttempt(ctx, r.ID, "acme/api#1", token, "REQUEST_CHANGES", PostAttempt{CommitID: "h1"}))
}

func TestStoreSetComment_KeepsTheStoredVerdictAndHead(t *testing.T) {
	ctx := testCtx(t)
	s := newTestStore(t)
	r, err := s.Create(ctx, testTour(t, "a"), false, true)
	require.NoError(t, err)
	require.NoError(t, s.SetVerdict(ctx, r.ID, "a", "request_changes", "", "h1"))
	require.NoError(t, s.SetComment(ctx, r.ID, "a", "needs a test"))
	got, err := s.Get(ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "request_changes", got.Stops[0].Verdict, "a window that still shows an older verdict must not resend it")
	assert.Equal(t, "needs a test", got.Stops[0].Comment)
	shas, err := s.ReviewedSHAs(ctx, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "h1", shas["a"])
	assert.ErrorIs(t, s.SetComment(ctx, r.ID, "zz", "x"), ErrNotFound)
}

func TestCheckPost_StopsOfThePR(t *testing.T) {
	stops := []model.GuideStop{
		{ID: "a", Title: "A", PR: "acme/api#1", Verdict: "approve"},
		{ID: "b", Title: "B", PR: "Acme/API#1", Verdict: "skip"},
		{ID: "c", Title: "C", PR: "acme/api#2", Verdict: "request_changes"},
		{ID: "d", Title: "D", PR: "acme/api#1"},
	}
	assert.NoError(t, CheckPost(stops, map[string]string{"a": "h"}, "ACME/api#1", "APPROVE", "h"))
	assert.ErrorContains(t, CheckPost(stops, nil, "acme/api#1", "REQUEST_CHANGES", ""), "changed; review the summary again")
	assert.ErrorContains(t, CheckPost(stops, map[string]string{"a": "old"}, "acme/api#1", "APPROVE", "h"), `on "A"`)
	assert.ErrorContains(t, CheckPost(stops, map[string]string{}, "acme/api#1", "APPROVE", "h"), `on "A"`, "a verdict with no known head, as a shared tour carries")
	assert.NoError(t, CheckPost(stops, nil, "acme/api#1", "APPROVE", ""), "no head yet skips the head check")
	stops[1].Verdict = "request_changes"
	assert.ErrorContains(t, CheckPost(stops, map[string]string{"a": "h", "b": "h"}, "acme/api#1", "APPROVE", "h"), "changed; review the summary again")
}
