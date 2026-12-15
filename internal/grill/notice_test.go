package grill

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestStoreNotices_AgentStartsAsksAndReplies_Noticed(t *testing.T) {
	s := newTestStore(t)
	var got []string
	s.OnNotice = func(n model.Notice) {
		assert.Equal(t, model.NoticeGrill, n.Kind)
		assert.Equal(t, "Habits", n.Title)
		got = append(got, n.Body)
	}
	g := newGrill(t, s, question("q1", 1, "A"))
	ctx := testCtx(t)

	require.NoError(t, s.Update(ctx, g.ID, Update{Questions: []model.GrillQuestionSpec{question("q2", 2, "B")}}))
	require.NoError(t, s.Update(ctx, g.ID, Update{Replies: []Reply{{QuestionID: "q1", BodyMD: "Yes."}}}))
	require.NoError(t, s.Update(ctx, g.ID, Update{Reopen: []string{"q1"}}))
	note := "Round two."
	require.NoError(t, s.Update(ctx, g.ID, Update{Note: &note}))

	assert.Equal(t, []string{"An agent started a design grill.", "Questions are waiting for your answers.", "An agent replied.", "Questions are waiting for your answers."}, got)
}
