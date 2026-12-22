// Package live delivers the server build's change events to each user's open event streams.
package live

import "sync"

// Event is a named change notice; Data is the payload its frontend listener receives.
type Event struct {
	Name string
	Data any
}

// buffer is how many events a stream may fall behind by before it starts losing them.
const buffer = 64

// Hub fans each user's events out to that user's subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[int64]map[chan Event]struct{}
}

// NewHub returns a Hub with no subscribers.
func NewHub() *Hub {
	return &Hub{subs: map[int64]map[chan Event]struct{}{}}
}

// Publish sends e to every subscriber of user. A subscriber too far behind misses it rather than stall the
// publisher; the frontend reloads what an event names, so a later event brings it up to date.
func (h *Hub) Publish(user int64, e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[user] {
		select {
		case ch <- e:
		default:
		}
	}
}

// Listening reports whether user has a subscriber.
func (h *Hub) Listening(user int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[user]) > 0
}

// Subscribe returns a channel of user's events, and the function that ends the subscription.
func (h *Hub) Subscribe(user int64) (<-chan Event, func()) {
	ch := make(chan Event, buffer)
	h.mu.Lock()
	if h.subs[user] == nil {
		h.subs[user] = map[chan Event]struct{}{}
	}
	h.subs[user][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs[user], ch)
		if len(h.subs[user]) == 0 {
			delete(h.subs, user)
		}
	}
}
