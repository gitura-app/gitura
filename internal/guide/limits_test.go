package guide

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"app/internal/agentstore"
	"app/internal/model"
)

func TestAddStops_LargerThanTheLimit_IsRefused(t *testing.T) {
	ctx := testCtx(t)
	s := newTestStore(t)
	r, err := s.Create(ctx, testTour(t, "a"), true, false)
	require.NoError(t, err)
	s.Limits = agentstore.Limits{Bytes: 200}

	_, err = s.AddStops(ctx, r.ID, []model.GuideStop{{ID: "b", Title: strings.Repeat("b", 200), PR: "acme/api#1"}}, "")

	require.ErrorContains(t, err, "validation: this batch of stops is")
}

func TestLimits_Zero_AllowsAnything(t *testing.T) {
	require.NoError(t, agentstore.Limits{}.CheckOpen(1_000_000, "items", ""))
	require.NoError(t, agentstore.Limits{}.CheckBytes("body", 1<<30))
}
