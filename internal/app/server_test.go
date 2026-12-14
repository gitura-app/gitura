package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"app/internal/model"
	"app/internal/remote"
)

type emitted struct {
	name string
	data any
}

func TestRelay_ServerEvents_EmitsKnownOnesWithTheirPayloads(t *testing.T) {
	a := New("")
	var got []emitted
	a.Emit = func(name string, data any) { got = append(got, emitted{name, data}) }

	a.relay(remote.Event{Name: "inbox:updated", Data: []byte(`{"item_id":"i1"}`)})
	a.relay(remote.Event{Name: "grill:open", Data: []byte("null")})
	a.relay(remote.Event{Name: "pr:load-progress", Data: []byte(`{}`)})
	a.relay(remote.Event{Name: "guide:updated", Data: []byte(`not json`)})

	assert.Equal(t, []emitted{{"inbox:updated", model.InboxUpdate{ItemID: "i1"}}, {"grill:open", nil}}, got)
}

func TestServerForward_NotFollowing_ReturnsNil(t *testing.T) {
	assert.Nil(t, ServerForward(New("")))
}
