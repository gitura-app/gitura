// Package agentstore holds what the guide, grill and inbox stores share: quotas, timestamps, waiters and the poller that follows other processes' writes.
package agentstore

import "fmt"

// Limits caps what one user keeps in a store; a zero field is no cap, as on the desktop.
type Limits struct {
	// Open caps the items the user has not finished.
	Open int
	// Bytes caps the largest payload of one item, such as an inbox body or a grill's visual.
	Bytes int
}

// CheckOpen refuses one more item when the user already has l.Open open ones; what names them in the
// message, such as "open guided reviews", and done says how to free a place.
func (l Limits) CheckOpen(open int, what, done string) error {
	if l.Open > 0 && open >= l.Open {
		return fmt.Errorf("validation: you have %d %s, the most you can keep. %s", open, what, done)
	}
	return nil
}

// CheckBytes refuses a payload, name, of n bytes above l.Bytes.
func (l Limits) CheckBytes(name string, n int) error {
	if l.Bytes > 0 && n > l.Bytes {
		return fmt.Errorf("validation: %s is %d bytes, over the limit of %d bytes", name, n, l.Bytes)
	}
	return nil
}
