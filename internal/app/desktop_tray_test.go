package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClosesToTray_Toggle_OffUnlessTurnedOn(t *testing.T) {
	a := New("")
	a.prefs = fixedPrefs(nil)
	assert.False(t, a.closesToTray())
	a.prefs = fixedPrefs{closeToTrayToggle: true}
	assert.True(t, a.closesToTray())
}

func TestFollowCount_FailedCount_TriesAgainWithoutAChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		changed := make(chan struct{}, 1)
		answers := []int{-1, 3, 0} // -1 fails
		calls := 0
		shown := make(chan int, 1)
		go followCount(ctx, changed, func() (int, error) {
			calls++
			if n := answers[calls-1]; n >= 0 {
				return n, nil
			}
			return 0, errors.New("server: unreachable")
		}, func(n int) error {
			shown <- n
			return nil
		})

		changed <- struct{}{}
		synctest.Wait()
		assert.Empty(t, shown)

		time.Sleep(trayRetry)
		assert.Equal(t, 3, <-shown)

		time.Sleep(10 * trayRetry)
		synctest.Wait()
		assert.Equal(t, 2, calls, "a count that succeeded waits for the next change")

		changed <- struct{}{}
		assert.Equal(t, 0, <-shown)
	})
}

func TestTrayIcon_Counts_BadgeOnlyWhenItemsWait(t *testing.T) {
	logo := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(logo, logo.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)

	icon := func(n int) []byte {
		b, err := trayIcon(logo, n)
		require.NoError(t, err)
		return b
	}
	badged := func(n int) bool {
		img, err := png.Decode(bytes.NewReader(icon(n)))
		require.NoError(t, err)
		require.Equal(t, image.Rect(0, 0, trayIconSize, trayIconSize), img.Bounds())
		// The pill's right edge, clear of the text.
		return color.RGBAModel.Convert(img.At(trayIconSize-2, trayIconSize-trayBadgeSize/2)) == trayBadgeColor
	}

	assert.False(t, badged(0))
	for _, n := range []int{1, 12, 99, 100} {
		assert.True(t, badged(n), n)
	}
	assert.NotEqual(t, icon(1), icon(2))
	assert.NotEqual(t, icon(99), icon(100))
	assert.Equal(t, icon(100), icon(5000), "every count past 99 reads 99+")
}
