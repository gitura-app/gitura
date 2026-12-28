package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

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
