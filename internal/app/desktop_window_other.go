//go:build !linux || !cgo || gtk3 || purego

package app

import "github.com/wailsapp/wails/v3/pkg/application"

func wmWindowButtons() []string {
	return allWindowButtons
}

func activateWindow(application.Window, string) {}
