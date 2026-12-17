package agentstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFollowedPoll_DeleteAndCreateBetweenPolls_ReportsList(t *testing.T) {
	ids := "a"
	tables := Tables{
		Fingerprint:  func(context.Context) (string, string, error) { return ids, "2024-01-01T00:00:00.000Z", nil },
		UpdatedAfter: func(context.Context, string) ([]string, error) { return nil, nil },
		ChangesAfter: func(context.Context, int64) ([]Change, error) { return nil, nil },
	}
	var seen followed
	require.NoError(t, seen.poll(t.Context(), tables, func(string) {}))

	ids = "b"
	var reported []string
	require.NoError(t, seen.poll(t.Context(), tables, func(id string) { reported = append(reported, id) }))
	assert.Equal(t, []string{""}, reported, "the same count and timestamps hide the deletion; waiters on it must still wake")
}
