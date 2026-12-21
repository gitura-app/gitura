package grill

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/agentstore"
	"app/internal/model"
	"app/internal/testdb"
)

// testCtxs holds each test's context, which carries its stores' database.
var testCtxs sync.Map

// testCtx returns the context of t's stores.
func testCtx(t *testing.T) context.Context {
	ctx, ok := testCtxs.Load(t)
	require.True(t, ok, "newTestStore not called")
	return ctx.(context.Context)
}

// newTestStore returns a store over a fresh database.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	ctx, user := testdb.Context(t)
	testCtxs.Store(t, ctx)
	t.Cleanup(func() { testCtxs.Delete(t) })
	return NewStore(user)
}

// twoStores returns two stores of one user over one fresh database, as two processes would have.
func twoStores(t *testing.T) (*Store, *Store) {
	t.Helper()
	s := newTestStore(t)
	return s, NewStore(s.user)
}

func question(id string, round int, rec string) model.GrillQuestionSpec {
	rated := map[string]string{"ux": "good", "correct": "mixed", "risk": "good", "cost": "na"}
	return model.GrillQuestionSpec{
		ID: id, Round: round, Title: "Question " + id, Body: "Context.", Level: "check", LevelReason: "high stakes, clear answer",
		Options: []model.GrillOption{{Key: "A", Text: "First", Ratings: rated}, {Key: "B", Text: "Second", Ratings: rated}},
		Rec:     model.GrillRecommendation{Option: rec, Why: "Because."},
	}
}

func newGrill(t *testing.T, s *Store, qs ...model.GrillQuestionSpec) model.GrillSession {
	t.Helper()
	g, err := s.Create(testCtx(t), Start{Topic: "Habits", Intent: "Track habits.", Project: t.TempDir(), Questions: qs})
	require.NoError(t, err)
	return g
}

func byID(g model.GrillSession, id string) model.GrillQuestion {
	for _, q := range g.Questions {
		if q.ID == id {
			return q
		}
	}
	return model.GrillQuestion{}
}

func TestStoreCreate_FirstRound_StoresQuestionsAndDefaults(t *testing.T) {
	s := newTestStore(t)
	g := newGrill(t, s, question("q1", 1, "A"), question("q2", 1, "B"))
	assert.Equal(t, "open", g.Status)
	assert.Equal(t, "docs/design.md", g.Doc)
	assert.Equal(t, DefaultAxes, g.Axes)
	assert.True(t, g.UseSubagent)
	require.Len(t, g.Questions, 2)
	assert.Equal(t, "open", g.Questions[0].Status)
	assert.Nil(t, g.Questions[0].Answer)
	assert.False(t, g.Working)

	list, err := s.List(testCtx(t))
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, 2, list[0].Questions)
}

func TestStoreCreate_InvalidInput_ReturnsValidationError(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	project := t.TempDir()
	yours := question("q1", 1, "A")
	yours.Level = "yours"
	badRec := question("q1", 1, "C")
	cases := map[string]Start{
		"relative project": {Topic: "x", Project: "rel"},
		"doc outside":      {Topic: "x", Project: project, Doc: "../x.md"},
		"no topic":         {Project: project},
		"rated yours":      {Topic: "x", Project: project, Questions: []model.GrillQuestionSpec{yours}},
		"rec not option":   {Topic: "x", Project: project, Questions: []model.GrillQuestionSpec{badRec}},
	}
	for name, in := range cases {
		_, err := s.Create(ctx, in)
		assert.ErrorContains(t, err, "validation:", name)
	}
}

func TestDocPath_AbsoluteInsideProject_ReturnsRelative(t *testing.T) {
	project := t.TempDir()
	doc, err := docPath(project, filepath.Join(project, "docs", "x.md"))
	require.NoError(t, err)
	assert.Equal(t, "docs/x.md", doc)
}

func TestStoreStage_SecondAnswer_ReplacesFirst(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "accept"}}))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionNote, QuestionID: "q1", Text: " why A? "}))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionDefer, QuestionID: "q1"}))

	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	require.Len(t, g.Staged, 2)
	assert.Equal(t, ActionNote, g.Staged[0].Type)
	assert.Equal(t, "why A?", g.Staged[0].Text)
	assert.Equal(t, ActionDefer, g.Staged[1].Type)
	assert.NotEmpty(t, g.Staged[0].ID)

	require.NoError(t, s.Unstage(ctx, g.ID, g.Staged[0].ID))
	require.NoError(t, s.Discard(ctx, g.ID, "q1"))
	g, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Empty(t, g.Staged)
}

func TestStoreStage_InvalidAction_ReturnsError(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	cases := map[string]model.GrillAction{
		"unknown option":  {Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "option", Option: "Z"}},
		"multi on single": {Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "option", Options: []string{"A"}}},
		"empty note":      {Type: ActionNote, QuestionID: "q1", Text: "  "},
		"sent at once":    {Type: ActionExplore, QuestionID: "q1"},
		"no question":     {Type: ActionAnswer, QuestionID: "q9", Answer: &model.GrillAnswer{Kind: "accept"}},
	}
	for name, a := range cases {
		assert.Error(t, s.Stage(ctx, g.ID, a), name)
	}
}

func TestStoreSend_StagedChanges_AppliesThemAndLogsOneSend(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"), question("q2", 1, "A"))
	require.NoError(t, s.SetVisual(ctx, g.ID, "prototype", "<p>v1</p>", "first"))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "option", Option: "B"}}))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionNote, QuestionID: "q2", Text: "what about C?"}))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionDefer, QuestionID: "q2"}))
	require.NoError(t, s.Send(ctx, g.ID, false))

	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Empty(t, g.Staged)
	assert.Equal(t, "answered", byID(g, "q1").Status)
	assert.Equal(t, &model.GrillAnswer{Kind: "option", Option: "B"}, byID(g, "q1").Answer)
	assert.Equal(t, "deferred", byID(g, "q2").Status)
	require.Len(t, byID(g, "q2").Messages, 1)
	assert.Equal(t, "user", byID(g, "q2").Messages[0].Author)
	assert.True(t, g.Visual.OutOfDate)
	assert.True(t, g.Working)
	assert.Len(t, g.Pending, 3)

	sends, err := s.Sends(ctx, g.ID, 0)
	require.NoError(t, err)
	require.Len(t, sends, 1)
	assert.True(t, sends[0].Subagent)
	assert.Len(t, sends[0].Actions, 3)
	assert.Empty(t, sends[0].Actions[0].ID)
}

func TestStoreSend_NothingStaged_AsksForMoreQuestions(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Send(ctx, g.ID, false))
	sends, err := s.Sends(ctx, g.ID, 0)
	require.NoError(t, err)
	require.Len(t, sends, 1)
	require.Len(t, sends[0].Actions, 1)
	assert.Equal(t, ActionContinue, sends[0].Actions[0].Type)
}

func TestStoreSend_Finish_SendsFinishAfterStaged(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "accept"}}))
	require.NoError(t, s.Send(ctx, g.ID, true))
	sends, err := s.Sends(ctx, g.ID, 0)
	require.NoError(t, err)
	require.Len(t, sends, 1)
	require.Len(t, sends[0].Actions, 2)
	assert.Equal(t, ActionFinish, sends[0].Actions[1].Type)
}

func TestStoreStage_FinishPending_ReturnsValidationError(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Send(ctx, g.ID, true))
	accept := model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "accept"}}
	assert.ErrorContains(t, s.Stage(ctx, g.ID, accept), "finishing")
	assert.ErrorContains(t, s.Ask(ctx, g.ID, "q1", "why?"), "finishing")
	assert.ErrorContains(t, s.Send(ctx, g.ID, false), "finishing")
}

func TestStoreSendNow_AskExploreVisualize_LeaveStagedAlone(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.SetUseSubagent(ctx, g.ID, false))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionDefer, QuestionID: "q1"}))
	require.NoError(t, s.Ask(ctx, g.ID, "q1", "why?"))
	require.NoError(t, s.Explore(ctx, g.ID, "q1"))
	require.NoError(t, s.Visualize(ctx, g.ID))

	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Len(t, g.Staged, 1)
	assert.True(t, byID(g, "q1").Exploring)
	assert.True(t, g.Visual.Drawing)
	assert.Len(t, byID(g, "q1").Messages, 1)
	sends, err := s.Sends(ctx, g.ID, 0)
	require.NoError(t, err)
	require.Len(t, sends, 3)
	assert.False(t, sends[0].Subagent)
}

func TestStoreUpdate_Settled_HoldsUntilANewRound(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	settled := true
	require.NoError(t, s.Update(ctx, g.ID, Update{Settled: &settled}))
	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{question("q1", 1, "B")}}))
	got, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.True(t, got.Settled, "a revised question is no new round")

	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{question("q2", 2, "A")}, Settled: &settled}))
	got, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.False(t, got.Settled, "a new question wins over settled in the same update")
}

func TestStoreUpdate_ChangedRec_MarksUpdatedUntilAnswered(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	note := "Round 2 is up."
	require.NoError(t, s.Update(ctx, g.ID, Update{
		Questions: []model.GrillQuestionSpec{question("q1", 1, "B"), withDeps(question("q2", 2, "A"), "q1")},
		Replies:   []Reply{{QuestionID: "q1", BodyMD: "Changed my mind."}, {BodyMD: "Visual note."}},
		Explore:   []Explored{{QuestionID: "q1", Rows: []model.GrillExploreRow{{Option: "A", Pros: []string{"p"}, Cons: []string{"c"}}, {Option: "B", Pros: []string{"p"}, Cons: []string{"c"}}}}},
		Terms:     []model.GrillTerm{{Term: "Habit", Def: "A thing done daily."}},
		Note:      &note,
	}))
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	require.Len(t, g.Questions, 2)
	assert.True(t, byID(g, "q1").Updated)
	assert.False(t, byID(g, "q2").Updated)
	assert.Len(t, byID(g, "q1").Explore, 2)
	assert.Equal(t, "agent", byID(g, "q1").Messages[0].Author)
	assert.Len(t, g.Visual.Messages, 1)
	assert.Equal(t, note, g.Note)
	assert.Len(t, g.Terms, 1)

	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "accept"}}))
	require.NoError(t, s.Send(ctx, g.ID, false))
	g, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.False(t, byID(g, "q1").Updated)
}

func withDeps(q model.GrillQuestionSpec, deps ...string) model.GrillQuestionSpec {
	q.Deps = deps
	return q
}

func TestStoreUpdate_ReopenWithNewRec_MarksUpdated(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Update(ctx, g.ID, Update{Answers: []Answered{{QuestionID: "q1", Answer: model.GrillAnswer{Kind: "accept"}}}}))
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, "answered", byID(g, "q1").Status)

	require.NoError(t, s.Update(ctx, g.ID, Update{Reopen: []string{"q1"}, Questions: []model.GrillQuestionSpec{question("q1", 1, "B")}}))
	g, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, "reopened", byID(g, "q1").Status)
	assert.True(t, byID(g, "q1").Updated)
}

func TestStoreUpdate_OptionsDropAnswer_ReopensQuestion(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionAnswer, QuestionID: "q1", Answer: &model.GrillAnswer{Kind: "option", Option: "B"}}))
	require.NoError(t, s.Send(ctx, g.ID, false))
	q := question("q1", 1, "A")
	q.Options = []model.GrillOption{{Key: "A", Text: "First"}, {Key: "C", Text: "Third"}}
	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{q}}))
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, "reopened", byID(g, "q1").Status)
	assert.Nil(t, byID(g, "q1").Answer)
}

func TestStoreUpdate_AcceptedRecChanges_ReopensQuestion(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"), question("q2", 1, "A"))
	accept := model.GrillAnswer{Kind: "accept"}
	require.NoError(t, s.Update(ctx, g.ID, Update{Answers: []Answered{{QuestionID: "q1", Answer: accept}, {QuestionID: "q2", Answer: accept}}}))
	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{question("q1", 1, "B"), question("q2", 1, "A")}}))
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, "reopened", byID(g, "q1").Status)
	assert.Equal(t, "answered", byID(g, "q2").Status)
}

func TestStoreUpdate_OptionKeysChange_ClearsComparison(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"), question("q2", 1, "A"))
	rows := []model.GrillExploreRow{{Option: "A", Pros: []string{"p"}, Cons: []string{"c"}}, {Option: "B", Pros: []string{"p"}, Cons: []string{"c"}}}
	require.NoError(t, s.Update(ctx, g.ID, Update{Explore: []Explored{{QuestionID: "q1", Rows: rows}, {QuestionID: "q2", Rows: rows}}}))
	q1 := question("q1", 1, "A")
	q1.Options = []model.GrillOption{{Key: "A", Text: "First"}, {Key: "C", Text: "Third"}}
	q2 := question("q2", 1, "A")
	q2.Options[1].Text = "Second, reworded"
	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{q1, q2}}))
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Empty(t, byID(g, "q1").Explore)
	assert.Len(t, byID(g, "q2").Explore, 2)
}

func TestStoreUpdate_BadInput_ReturnsError(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	cases := map[string]Update{
		"unknown dep":    {Questions: []model.GrillQuestionSpec{withDeps(question("q2", 2, "A"), "q9")}},
		"twice":          {Questions: []model.GrillQuestionSpec{question("q2", 2, "A"), question("q2", 2, "A")}},
		"explore rows":   {Explore: []Explored{{QuestionID: "q1", Rows: []model.GrillExploreRow{{Option: "A", Pros: []string{"p"}, Cons: []string{"c"}}}}}},
		"reply nowhere":  {Replies: []Reply{{QuestionID: "q9", BodyMD: "x"}}},
		"reopen nowhere": {Reopen: []string{"q9"}},
		"unknown axis":   {Questions: []model.GrillQuestionSpec{withRating(question("q2", 2, "A"), "speed")}},
		"empty reply":    {Replies: []Reply{{QuestionID: "q1", BodyMD: " "}}},
	}
	for name, u := range cases {
		assert.Error(t, s.Update(ctx, g.ID, u), name)
	}
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Len(t, g.Questions, 1, "a failed update changes nothing")
}

func withRating(q model.GrillQuestionSpec, axis string) model.GrillQuestionSpec {
	q.Options[0].Ratings = map[string]string{axis: "good"}
	return q
}

func TestStoreVisual_SetAndFail_TracksVersionAndDrawing(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	assert.Error(t, s.SetVisual(ctx, g.ID, "", "<p/>", "no kind yet"))
	require.NoError(t, s.Visualize(ctx, g.ID))
	require.NoError(t, s.SetVisual(ctx, g.ID, "diagram", "<p>1</p>", "v1"))
	require.NoError(t, s.SetDrawing(ctx, g.ID, true, ""))
	require.NoError(t, s.SetDrawing(ctx, g.ID, false, "The draw failed."))
	require.NoError(t, s.SetVisual(ctx, g.ID, "", "<p>2</p>", "v2"))

	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, g.Visual.Version)
	assert.Equal(t, "diagram", g.Visual.Kind)
	assert.Equal(t, "<p>2</p>", g.Visual.HTML)
	assert.False(t, g.Visual.Drawing)
	require.Len(t, g.Visual.Messages, 1)
	assert.Equal(t, "The draw failed.", g.Visual.Messages[0].Body)
}

func TestStoreWait_SendArrives_ReturnsItAndAcknowledges(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	got := make(chan []Send, 1)
	go func() {
		sends, err := s.Wait(ctx, g.ID, g.LastSeq, 5*time.Second)
		assert.NoError(t, err)
		got <- sends
	}()
	require.Eventually(t, func() bool {
		g, err := s.Get(ctx, g.ID)
		return err == nil && g.ListenUntil > agentstore.FormatStamp(time.Now())
	}, 2*time.Second, 10*time.Millisecond, "listening while waiting")
	require.NoError(t, s.Ask(ctx, g.ID, "q1", "why?"))
	sends := <-got
	require.Len(t, sends, 1)

	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.True(t, g.Working, "working until the agent waits again")
	_, err = s.Wait(ctx, g.ID, sends[0].Seq, 10*time.Millisecond)
	require.NoError(t, err)
	g, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.False(t, g.Working)
}

func TestStoreUpdate_AfterSeq_AcknowledgesSendsUpToIt(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Ask(ctx, g.ID, "q1", "why?"))
	sends, err := s.Wait(ctx, g.ID, g.LastSeq, time.Second)
	require.NoError(t, err)
	require.Len(t, sends, 1)
	require.NoError(t, s.Ask(ctx, g.ID, "q1", "and?"))

	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{question("q2", 2, "A")}}))
	g, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Len(t, g.Pending, 2, "an update without after_seq acknowledges nothing")

	require.NoError(t, s.Update(ctx, g.ID, Update{AfterSeq: sends[0].Seq}))
	g, err = s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, sends[0].Seq, g.HandledSeq)
	require.Len(t, g.Pending, 1)
	assert.Equal(t, "and?", g.Pending[0].Text)
}

func TestStoreWait_ContextCancelled_StopsListening(t *testing.T) {
	s := newTestStore(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	ctx, cancel := context.WithTimeout(testCtx(t), 50*time.Millisecond)
	defer cancel()
	_, err := s.Wait(ctx, g.ID, 0, time.Minute)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	g, err = s.Get(testCtx(t), g.ID)
	require.NoError(t, err)
	assert.LessOrEqual(t, g.ListenUntil, agentstore.FormatStamp(time.Now()))
}

func TestStoreFinish_Finished_RefusesChangesAndHandlesSends(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Send(ctx, g.ID, true))
	require.NoError(t, s.Finish(ctx, g.ID, "docs/habits.md"))
	g, err := s.Get(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, "finished", g.Status)
	assert.Equal(t, "docs/habits.md", g.Doc)
	assert.False(t, g.Working)
	path, err := s.DocPath(ctx, g.ID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(g.Project, "docs", "habits.md"), path)

	assert.ErrorContains(t, s.Stage(ctx, g.ID, model.GrillAction{Type: ActionDefer, QuestionID: "q1"}), "finished")
	assert.ErrorContains(t, s.Update(ctx, g.ID, Update{}), "finished")
}

func TestStoreDelete_Grill_RemovesIt(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	g := newGrill(t, s, question("q1", 1, "A"))
	require.NoError(t, s.Delete(ctx, g.ID))
	_, err := s.Get(ctx, g.ID)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStoreFollow_ChangeFromAnotherProcess_Reports(t *testing.T) {
	writer, follower := twoStores(t)
	ctx, cancel := context.WithCancel(testCtx(t))
	defer cancel()
	reported := make(chan string, 16)
	follower.OnChange = func(id string) { reported <- id }
	follower.Follow(ctx, 10*time.Millisecond)

	g := newGrill(t, writer, question("q1", 1, "A"))
	seen := map[string]bool{}
	require.Eventually(t, func() bool {
		for {
			select {
			case id := <-reported:
				seen[id] = true
			default:
				return seen[""] && seen[g.ID]
			}
		}
	}, 2*time.Second, 10*time.Millisecond)
}

func TestStoreWait_IdleGrill_KeepsUpdatedAtAndReportsToFollower(t *testing.T) {
	writer, follower := twoStores(t)
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	writer.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	ctx, cancel := context.WithCancel(testCtx(t))
	defer cancel()

	idle := newGrill(t, writer, question("q1", 1, "A"))
	newer := newGrill(t, writer, question("q1", 1, "A"))
	reported := make(chan string, 16)
	follower.OnChange = func(id string) { reported <- id }
	follower.Follow(ctx, 10*time.Millisecond)

	_, err := writer.Wait(ctx, idle.ID, idle.LastSeq, 10*time.Millisecond)
	require.NoError(t, err)

	got, err := writer.Get(ctx, idle.ID)
	require.NoError(t, err)
	assert.Equal(t, idle.UpdatedAt, got.UpdatedAt)
	list, err := writer.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, []string{newer.ID, idle.ID}, []string{list[0].ID, list[1].ID})
	require.Eventually(t, func() bool {
		select {
		case id := <-reported:
			return id == idle.ID
		default:
			return false
		}
	}, 2*time.Second, 10*time.Millisecond)
}

func TestCheckAnswer_Multi_TakesOptions(t *testing.T) {
	q := question("q1", 1, "")
	q.Multi, q.Rec = true, model.GrillRecommendation{Options: []string{"A", "B"}, Why: "Both."}
	assert.NoError(t, checkAnswer(q, &model.GrillAnswer{Kind: "option", Options: []string{"B"}}))
	assert.Error(t, checkAnswer(q, &model.GrillAnswer{Kind: "option", Option: "B"}))
	assert.Error(t, checkAnswer(q, &model.GrillAnswer{Kind: "option", Options: []string{"B", "B"}}))
	assert.Error(t, checkAnswer(q, &model.GrillAnswer{Kind: "text"}))
	assert.NoError(t, checkAnswer(q, &model.GrillAnswer{Kind: "text", Text: "Neither"}))
	_, err := normalizeQuestion(q, DefaultAxes, func(string) bool { return false })
	assert.NoError(t, err)
}

func TestNormalizeTerms_SameName_Replaces(t *testing.T) {
	out, err := normalizeTerms([]model.GrillTerm{{Term: "Habit", Def: "old"}}, []model.GrillTerm{{Term: "habit", Def: "new"}, {Term: "Streak", Def: "days"}})
	require.NoError(t, err)
	require.Len(t, out, 2)
	assert.Equal(t, "new", out[0].Def)
}
