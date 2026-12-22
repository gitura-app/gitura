package live_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"app/internal/live"
)

func TestHubPublish_TwoUsers_DeliversOnlyToTheOwner(t *testing.T) {
	h := live.NewHub()
	mine, stopMine := h.Subscribe(1)
	defer stopMine()
	theirs, stopTheirs := h.Subscribe(2)
	defer stopTheirs()

	h.Publish(1, live.Event{Name: "inbox:updated"})

	assert.Equal(t, "inbox:updated", (<-mine).Name)
	assert.Empty(t, theirs)
}

func TestHubPublish_AfterUnsubscribe_DeliversNothing(t *testing.T) {
	h := live.NewHub()
	ch, stop := h.Subscribe(1)
	assert.True(t, h.Listening(1))
	assert.False(t, h.Listening(2))
	stop()
	assert.False(t, h.Listening(1))

	h.Publish(1, live.Event{Name: "inbox:updated"})

	assert.Empty(t, ch)
}
