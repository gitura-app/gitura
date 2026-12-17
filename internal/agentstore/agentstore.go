package agentstore

import (
	"fmt"
	"sync"
	"time"
	"unicode/utf8"
)

// timeLayout has a fixed width so timestamps sort as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// Stamp is t as the stores keep it: UTC, to the millisecond FormatStamp writes.
func Stamp(t time.Time) time.Time {
	return t.UTC().Truncate(time.Millisecond)
}

// FormatStamp writes t in the stores' fixed-width layout, which sorts as text.
func FormatStamp(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// ParseStamp reads a timestamp FormatStamp wrote; "" is the zero time.
func ParseStamp(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(timeLayout, s)
}

// CheckLen rejects v, named name in the error, when it is not valid UTF-8 or longer than limit bytes.
func CheckLen(name, v string, limit int) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("validation: %s is not valid UTF-8", name)
	}
	if len(v) > limit {
		return fmt.Errorf("validation: %s is longer than %d bytes", name, limit)
	}
	return nil
}

// Watchers wakes the waiters on an ID when it changes. The zero value is ready to use.
type Watchers struct {
	mu sync.Mutex
	m  map[string]chan struct{}
}

// Watch returns a channel closed at the next Wake of id or of "".
func (w *Watchers) Watch(id string) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.m == nil {
		w.m = map[string]chan struct{}{}
	}
	c, ok := w.m[id]
	if !ok {
		c = make(chan struct{})
		w.m[id] = c
	}
	return c
}

// Wake wakes the waiters on id, or every waiter when id is "": the list changing, maybe by another process
// deleting an entry whose waiters must see it gone.
func (w *Watchers) Wake(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for k, c := range w.m {
		if id == "" || k == id {
			close(c)
			delete(w.m, k)
		}
	}
}
