// Package main is the entry point for the gitura desktop application.
package main

import (
	_ "embed"
	"errors"
	"flag"
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"gitura/internal/app"
	"gitura/internal/guide"
)

// githubClientID is the GitHub OAuth app client ID.
// The value is baked in at build time via -ldflags "-X main.githubClientID=...".
// Falls back to a placeholder for local dev builds.
var githubClientID = "Ov23liFakeClientIDDev"

//go:embed build/appicon.png
var appIcon []byte

func main() {
	// `gitura mcp` is the stdio MCP server agents start; it relays to the running app.
	if len(os.Args) == 2 && os.Args[1] == "mcp" {
		if err := runMCPBridge(); err != nil {
			log.Fatal(err)
		}
		return
	}

	a := app.New(githubClientID)
	opts := application.Options{
		Name:        "gitura",
		Description: "Review GitHub pull requests",
		Services:    []application.Service{application.NewService(a)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Icon:        appIcon,
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	}
	if err := app.ConfigureLaunch(&opts, a, os.Args[1:], ".", os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		os.Exit(2)
	}
	app.Configure(&opts, a)

	// Wails turns WebKitGTK's DMA-BUF renderer off on NVIDIA; the page then drops what that costs (main.ts).
	url := "/"
	if v := os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER"); v != "" && v != "0" {
		url = "/?no-dmabuf"
	}

	wailsApp := application.New(opts)
	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      app.MainWindow,
		Title:     "gitura",
		Width:     1280,
		Height:    800,
		MinWidth:  900,
		MinHeight: 600,
		// Wails on Linux caps an unset max size at the monitor the window opened on, which
		// blocks widening it on a larger monitor.
		MaxWidth:         16384,
		MaxHeight:        16384,
		Frameless:        true, // the app draws its own title strip and window controls
		BackgroundColour: application.NewRGB(9, 9, 11),
		URL:              url,
		Linux:            application.LinuxWindow{Icon: appIcon, WebviewGpuPolicy: application.WebviewGpuPolicyAlways},
	})

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func runMCPBridge() error {
	path, err := guide.SocketPath()
	if err != nil {
		return err
	}
	return guide.Bridge(path, os.Stdin, os.Stdout, guide.LaunchApp, 30*time.Second)
}
