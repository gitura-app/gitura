package guide

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func TestStoreNotices_AgentActions_NoticedUserActionsNot(t *testing.T) {
	s := newTestStore(t)
	var got []model.Notice
	s.OnNotice = func(n model.Notice) { got = append(got, n) }
	ctx := testCtx(t)

	_, err := s.Create(ctx, testTour(t, "x"), false, true)
	require.NoError(t, err)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	_, err = s.AddStops(ctx, r.ID, testTour(t, "b", "c").Stops, "")
	require.NoError(t, err)
	_, err = s.AddMessage(ctx, r.ID, "a", "user", "Why?")
	require.NoError(t, err)
	_, err = s.AddMessage(ctx, r.ID, "a", "agent", "Because the cache\nwas stale.")
	require.NoError(t, err)

	want := []model.Notice{
		{Kind: model.NoticeReview, Title: "Stack", Body: "An agent started a guided review.", ID: r.ID},
		{Kind: model.NoticeReview, Title: "Stack", Body: "An agent added 2 stops.", ID: r.ID},
		{Kind: model.NoticeReview, Title: "Stack", Body: "Because the cache", ID: r.ID},
	}
	assert.Equal(t, want, got)
}
