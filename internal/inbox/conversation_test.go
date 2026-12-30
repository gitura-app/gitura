package inbox

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/agentstore"
	"app/internal/model"
)

func mustMessage(t *testing.T, s *Store, ref string, m AgentMessage) model.InboxItem {
	t.Helper()
	it, err := s.AddMessage(testCtx(t), ref, m)
	require.NoError(t, err)
	return it
}

func TestStoreAddMessage_AfterResponse_KeepsThePostAndReopens(t *testing.T) {
	s := newTestStore(t)
	first := mustPost(t, s, post("k", "T"))
	_, err := s.Respond(testCtx(t), first.ID, "", "Shorter, please")
	require.NoError(t, err)

	it := mustMessage(t, s, "k", AgentMessage{BodyMD: "\n---\n## **Shorter** draft\n\nHi Dana.\n"})

	assert.Equal(t, first.ID, it.ID)
	assert.Equal(t, StatusOpen, it.Status)
	assert.Equal(t, "Draft reply.", it.BodyMD)
	assert.Equal(t, "Shorter draft", it.Summary)
	assert.Equal(t, first.Actions, it.Actions, "omitted actions stay")
	assert.Equal(t, []string{KindPosted, KindResponse, KindMessage}, kinds(it))
	assert.Equal(t, "---\n## **Shorter** draft\n\nHi Dana.", last(it).Text)
	assert.Greater(t, it.CreatedAt, first.CreatedAt)
}

func TestStoreAddMessage_Actions_ReplaceOrRemoveTheButtons(t *testing.T) {
	s := newTestStore(t)
	it := mustPost(t, s, post("k", "T"))
	it = mustMessage(t, s, it.ID, AgentMessage{BodyMD: "Which one?", Summary: "Pick one", Actions: []model.InboxAction{{ID: "a", Label: "A"}}})
	assert.Equal(t, []model.InboxAction{{ID: "a", Label: "A", Style: "default"}}, it.Actions)
	assert.Equal(t, "Pick one", it.Summary)
	it = mustMessage(t, s, it.ID, AgentMessage{BodyMD: "Tell me more", Actions: []model.InboxAction{}})
	assert.Empty(t, it.Actions)
}

func TestStoreAddMessage_LongFirstLine_CutsSummaryBetweenCharacters(t *testing.T) {
	s := newTestStore(t)
	mustPost(t, s, post("k", "T"))
	it := mustMessage(t, s, "k", AgentMessage{BodyMD: "x" + strings.Repeat("é", maxLine)})
	assert.Equal(t, "x"+strings.Repeat("é", (maxLine-1)/2), it.Summary)
}

func TestStoreAddMessage_Refused_ReturnsError(t *testing.T) {
	s := newTestStore(t)
	s.Limits = agentstore.Limits{Bytes: 100}
	ctx := testCtx(t)
	mustPost(t, s, post("open", "T"))
	require.NoError(t, s.Dismiss(ctx, mustPost(t, s, post("done", "T")).ID))
	for name, tc := range map[string]struct {
		ref, want string
		m         AgentMessage
	}{
		"no body":     {"open", "validation:", AgentMessage{BodyMD: " \n"}},
		"bad action":  {"open", "validation:", AgentMessage{BodyMD: "x", Actions: []model.InboxAction{{ID: "a"}}}},
		"over limit":  {"open", "validation:", AgentMessage{BodyMD: strings.Repeat("x", 101)}},
		"done item":   {"done", "validation:", AgentMessage{BodyMD: "x"}},
		"unknown ref": {"nope", "notfound:", AgentMessage{BodyMD: "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.AddMessage(ctx, tc.ref, tc.m)
			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), tc.want), err.Error())
		})
	}
}

func TestStoreAddMessage_TooManyUnanswered_RefusedUntilTheUserResponds(t *testing.T) {
	s := newTestStore(t)
	it := mustPost(t, s, post("k", "T"))
	for range maxUnanswered {
		mustMessage(t, s, "k", AgentMessage{BodyMD: "Again"})
	}
	_, err := s.AddMessage(testCtx(t), "k", AgentMessage{BodyMD: "Again"})
	require.ErrorContains(t, err, "validation:")

	_, err = s.Respond(testCtx(t), it.ID, "", "Go on")
	require.NoError(t, err)
	mustMessage(t, s, "k", AgentMessage{BodyMD: "Thanks"})
}

func TestStoreRecordCommand_AgentAnsweredMeanwhile_StaysOpen(t *testing.T) {
	for name, answer := range map[string]func(*testing.T, *Store){
		"message": func(t *testing.T, s *Store) { mustMessage(t, s, "k", AgentMessage{BodyMD: "Here it is"}) },
		"re-post": func(t *testing.T, s *Store) { mustPost(t, s, withCommand(post("k", "T2"))) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestStore(t)
			p := post("k", "T")
			p.DoneOnResponse = true
			r := respondWithCommand(t, s, p)
			answer(t, s)
			require.NoError(t, s.RecordCommand(testCtx(t), r.Item.ID, model.RunResult{}))
			it, err := s.Get(testCtx(t), r.Item.ID)
			require.NoError(t, err)
			assert.Equal(t, StatusOpen, it.Status)
		})
	}
}

func TestStoreAddMessage_FollowingOrNot_NoticedOnce(t *testing.T) {
	for _, follow := range []bool{false, true} {
		s := newTestStore(t)
		mustPost(t, s, post("k", "T"))
		var got notices
		s.OnNotice = got.add
		if follow {
			s.Follow(testCtx(t), 10*time.Millisecond)
		}
		mustMessage(t, s, "k", AgentMessage{BodyMD: "Here it is"})
		assert.Eventually(t, func() bool { return len(got.titles()) == 1 }, 2*time.Second, 10*time.Millisecond)
		time.Sleep(50 * time.Millisecond)
		require.Len(t, got.titles(), 1)
		assert.Equal(t, "Here it is", got.list[0].Body)
	}
}

func TestMCPTools_Reply_ResponseSentJustBeforeItIsStillReturned(t *testing.T) {
	s := newTestStore(t)
	cs := connect(t, s)
	posted := call[postOut](t, cs, "post_inbox_item", post("k", "T"))
	_, err := s.Respond(testCtx(t), posted.ID, "", "One more thing")
	require.NoError(t, err)

	replied := call[replyOut](t, cs, "reply_to_inbox_item", map[string]any{"key": "k", "body_md": "Revised"})
	assert.Equal(t, replyOut{ID: posted.ID, Status: StatusOpen}, replied)

	waited := call[waitOut](t, cs, "wait_for_inbox_events", map[string]any{"after_seq": posted.LastSeq, "item_id": posted.ID, "timeout_seconds": 1})
	require.Len(t, waited.Events, 1, "the agent's own message is left out")
	assert.Equal(t, "One more thing", waited.Events[0].Text)
	toolError(t, cs, "reply_to_inbox_item", map[string]any{"id": posted.ID, "key": "k", "body_md": "x"})
	toolError(t, cs, "reply_to_inbox_item", map[string]any{"body_md": "x"})
}

func TestRunCLI_Reply_AddsMessageOrRefuses(t *testing.T) {
	s := newTestStore(t)
	it := mustPost(t, s, post("k", "T"))
	out := runCLI(t, s, `{"body_md":"Revised","actions":[]}`, "reply", "k")
	require.Equal(t, 0, out.code, out.stderr)
	assert.Equal(t, it.ID+"\n", out.stdout)
	got, err := s.Get(testCtx(t), it.ID)
	require.NoError(t, err)
	assert.Equal(t, "Revised", last(got).Text)
	assert.Empty(t, got.Actions)

	for _, bad := range []string{`{"body":"x"}`, `{"body_md":"x"}junk`, `{"body_md":"x"}{"actions":[]}`} {
		assert.Equal(t, 1, runCLI(t, s, bad, "reply", "k").code, bad)
	}
	assert.Equal(t, 2, runCLI(t, s, `{"body_md":"x"}`, "reply").code)
}
