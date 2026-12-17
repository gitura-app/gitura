package filelock

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLock_SecondLocker_WaitsForRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, err := Lock(path)
	require.NoError(t, err)

	acquired := make(chan func())
	go func() {
		second, err := Lock(path)
		if err == nil {
			acquired <- second
		}
	}()

	select {
	case <-acquired:
		t.Fatal("second lock acquired while the first was held")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	select {
	case second := <-acquired:
		second()
	case <-time.After(2 * time.Second):
		t.Fatal("second lock never acquired after release")
	}
}

func TestTryLock_WhileHeld_Refused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, held, err := TryLock(path)
	require.NoError(t, err)
	require.True(t, held)

	_, held, err = TryLock(path)
	require.NoError(t, err)
	assert.False(t, held)

	unlock()
	again, held, err := TryLock(path)
	require.NoError(t, err)
	assert.True(t, held)
	again()
}
