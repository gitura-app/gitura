package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"app/internal/logger"
)

const (
	trayIconSize  = 64
	trayBadgeSize = 38
)

// closeToTrayToggle is the toggle's id in the frontend's useToggles.ts.
const closeToTrayToggle = "close_to_tray"

// The logo's own green and near-black.
var (
	trayBadgeColor = color.RGBA{R: 0x34, G: 0xd3, B: 0x99, A: 0xff}
	trayTextColor  = color.RGBA{R: 0x09, G: 0x09, B: 0x0b, A: 0xff}
)

// ConfigureTray adds a tray icon showing how many inbox items wait on the user, drawn on the PNG logo. Only the
// window serving agents gets one, so more windows don't add more icons.
func ConfigureTray(wails *application.App, a *App, logo []byte) {
	if !a.serveMCP {
		return
	}
	src, err := png.Decode(bytes.NewReader(logo))
	if err != nil {
		logger.L.Warn("tray: could not read the logo", "err", err)
		return
	}
	icon, err := trayIcon(src, 0)
	if err != nil {
		logger.L.Warn("tray: could not draw the icon", "err", err)
		return
	}
	menu := wails.NewMenu()
	menu.Add("Open inbox").OnClick(func(*application.Context) { a.openInboxPage() })
	menu.AddSeparator()
	menu.Add("Quit gitura").OnClick(func(*application.Context) { wails.Quit() })
	tray := wails.SystemTray.New().SetIcon(icon).SetMenu(menu).OnClick(a.openInboxPage)
	// macOS writes the label beside the icon; elsewhere it names the tray item.
	if runtime.GOOS != "darwin" {
		tray.SetLabel("gitura")
	}

	if w, ok := wails.Window.GetByName(MainWindow); ok {
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			if a.closesToTray() && trayHosted(a.ctx) {
				e.Cancel()
				w.Hide()
			}
		})
	}

	changed := make(chan struct{}, 1)
	changed <- struct{}{}
	wails.Event.On("inbox:updated", func(*application.CustomEvent) {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	// The stores are open, and the tray can be redrawn, only once the app has started.
	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		a.followTrayCount(tray, src, changed)
	})
}

// closesToTray reports whether the user has closing the window leave the app running in the tray.
func (a *App) closesToTray() bool {
	p, err := a.preferences().load()
	if err != nil {
		logger.L.Warn("tray: settings unavailable; closing the window quits", "err", err)
		return false
	}
	return p.Toggles[closeToTrayToggle]
}

// trayHosted reports whether the desktop shows tray icons. A Linux desktop may not, as GNOME without an extension,
// and hiding the window there would leave no way to quit.
func trayHosted(ctx context.Context) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		logger.L.Warn("tray: no session bus; closing the window quits", "err", err)
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	const watcher = "org.kde.StatusNotifierWatcher"
	var hosted bool
	err = conn.Object(watcher, "/StatusNotifierWatcher").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, watcher, "IsStatusNotifierHostRegistered").
		Store(&hosted)
	if err != nil {
		logger.L.Warn("tray: the desktop shows no tray icons; closing the window quits", "err", err)
		return false
	}
	return hosted
}

// followTrayCount redraws tray whenever changed reports the inbox did, until the app shuts down.
func (a *App) followTrayCount(tray *application.SystemTray, logo image.Image, changed <-chan struct{}) {
	shown := 0
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-changed:
		}
		n, err := a.countShownInbox()
		if err != nil {
			logger.L.Warn("tray: could not count the inbox", "err", err)
			continue
		}
		if n == shown {
			continue
		}
		icon, err := trayIcon(logo, n)
		if err != nil {
			logger.L.Warn("tray: could not draw the icon", "err", err)
			continue
		}
		tray.SetIcon(icon)
		tray.SetTooltip(trayTooltip(n))
		shown = n
	}
}

// countShownInbox counts the open items of the inbox the app shows: the followed server's, or its own.
func (a *App) countShownInbox() (int, error) {
	s := a.server()
	if s == nil {
		return a.CountOpenInboxItems()
	}
	var n int
	err := s.Call(a.ctx, http.MethodGet, "/inbox/count", nil, &n)
	return n, err
}

// openInboxPage brings the window forward on the inbox.
func (a *App) openInboxPage() {
	raiseWindow()
	a.launch.Store(&launchTarget{inbox: true})
	a.emit("launch")
}

// trayTooltip is empty for an empty inbox, where the desktop shows the app's name.
func trayTooltip(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("Inbox (%d open)", n)
}

// trayIcon returns logo as a tray-sized PNG with n on a badge, as the image is the only place every platform
// shows a count; 0 gets no badge.
func trayIcon(logo image.Image, n int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, trayIconSize, trayIconSize))
	xdraw.CatmullRom.Scale(img, img.Bounds(), logo, logo.Bounds(), draw.Src, nil)
	if n > 0 {
		text := strconv.Itoa(n)
		if n > 99 {
			text = "99+"
		}
		if err := drawBadge(img, text); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("tray: %w", err)
	}
	return buf.Bytes(), nil
}

// drawBadge draws text on a pill in img's bottom right corner.
func drawBadge(img *image.RGBA, text string) error {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return fmt.Errorf("tray: %w", err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 34, DPI: 72})
	if err != nil {
		return fmt.Errorf("tray: %w", err)
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(trayTextColor), Face: face}
	bounds, _ := d.BoundString(text)
	textW, textH := bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y

	width := min(max(textW.Ceil()+16, trayBadgeSize), trayIconSize)
	pill := image.Rect(trayIconSize-width, trayIconSize-trayBadgeSize, trayIconSize, trayIconSize)
	draw.DrawMask(img, pill, image.NewUniform(trayBadgeColor), image.Point{}, pillMask(pill), pill.Min, draw.Over)

	d.Dot = fixed.Point26_6{
		X: fixed.I(pill.Min.X) + (fixed.I(pill.Dx())-textW)/2 - bounds.Min.X,
		Y: fixed.I(pill.Min.Y) + (fixed.I(pill.Dy())-textH)/2 - bounds.Min.Y,
	}
	d.DrawString(text)
	return nil
}

// pillMask is the antialiased shape of a pill filling r, which is at least as wide as it is high.
func pillMask(r image.Rectangle) *image.Alpha {
	mask := image.NewAlpha(r)
	radius := float64(r.Dy()) / 2
	left, right, middle := float64(r.Min.X)+radius, float64(r.Max.X)-radius, float64(r.Min.Y)+radius
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dist := math.Hypot(px-min(max(px, left), right), py-middle)
			mask.SetAlpha(x, y, color.Alpha{A: uint8(255 * min(max(radius-dist+0.5, 0), 1))})
		}
	}
	return mask
}
