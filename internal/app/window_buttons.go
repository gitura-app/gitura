package app

import (
	"slices"
	"strings"
)

var allWindowButtons = []string{"minimize", "maximize", "close"}

// WindowButtons lists the title strip's window buttons the window manager wants shown,
// in order, from "minimize", "maximize" and "close"; none in a server build, which has no window.
func (a *App) WindowButtons() []string {
	if serverMode {
		return []string{}
	}
	return wmWindowButtons()
}

// ServerMode reports whether this is a server build (-tags server), whose UI runs in a browser tab:
// native dialogs fail there and links must open in the browser rather than on the server.
func (a *App) ServerMode() bool {
	return serverMode
}

// windowButtons keeps the buttons named in a GTK decoration layout ("menu:minimize,maximize,close")
// that the compositor supports.
func windowButtons(layout string, canMinimize, canMaximize bool) []string {
	named := strings.FieldsFunc(layout, func(r rune) bool { return r == ',' || r == ':' })
	for i := range named {
		named[i] = strings.TrimSpace(named[i])
	}
	shown := []string{}
	for _, b := range allWindowButtons {
		if !slices.Contains(named, b) || (b == "minimize" && !canMinimize) || (b == "maximize" && !canMaximize) {
			continue
		}
		shown = append(shown, b)
	}
	return shown
}
