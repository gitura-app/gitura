//go:build !bridge

// Package main is the entry point for the gitura desktop application.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	laravel "go.laravel.com"

	"app/bootstrap"
	"app/internal/agentsock"
	"app/internal/app"
	"app/internal/inbox"
	"app/internal/remote"
	"app/models"
)

// githubClientID is gitura's GitHub OAuth app. Client IDs are public, so every build can sign in;
// override it with -ldflags "-X main.githubClientID=..." to use your own OAuth app.
var githubClientID = "Ov23li230n2XsI07KBVy"

//go:embed build/appicon.png
var appIcon []byte

func main() {
	if laravelCommand(os.Args[1:]) {
		laravel.Run(bootstrap.Options(spa(), landing))
		return
	}
	if runSubcommand(os.Args[1:]) {
		return
	}

	a := app.New(githubClientID)
	opts := application.Options{
		Name:        "gitura",
		Description: "Review GitHub pull requests",
		Services:    []application.Service{application.NewService(app.NewDesktop(a))},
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
	web, err := bootstrap.NewDesktop(context.Background(), a)
	if err != nil {
		log.Fatal(err)
	}

	app.Configure(&opts, a, web)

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

	app.ConfigureTray(wailsApp, a, appIcon)

	runErr := wailsApp.Run()
	if err := web.Close(); err != nil {
		log.Print(err)
	}
	if runErr != nil {
		log.Fatal(runErr)
	}
}

// laravelCommand reports whether args name a Laravel console command, such as `gitura serve` (the server
// build), `gitura migrate` or the `make:*` generators. Git refuses ":" in branch names, so a launch argument
// never contains one.
func laravelCommand(args []string) bool {
	return len(args) > 0 && (strings.Contains(args[0], ":") || slices.Contains([]string{"serve", "migrate"}, args[0]))
}

// spa is the built frontend the server build serves.
func spa() fs.FS {
	dist, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	return dist
}

// runSubcommand runs the window-less subcommands and reports whether args named one.
func runSubcommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	// `gitura mcp` is the stdio MCP server agents start; it relays to the running app, or with --server to a
	// gitura server.
	case "mcp":
		exitOnError(runMCP(args[1:]))
	// `gitura connect` and `gitura disconnect` have the app follow a gitura server or stop, as Settings → Server
	// does.
	case "connect":
		exitOnError(runConnect(args[1:]))
	case "disconnect":
		exitOnError(runDisconnect(args[1:]))
	// `gitura embed` serves the UI on a loopback port, for one page in another program on this machine.
	case "embed":
		exitOnError(runEmbed(args[1:]))
	// `gitura inbox` lets scripts post to and read the inbox without the app, or a gitura server's.
	case "inbox":
		os.Exit(runInbox(args[1:], localInbox))
	default:
		return false
	}
	return true
}

// exitOnError ends the process with a subcommand's error; -h has already printed its usage.
func exitOnError(err error) {
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}

// runConnect runs `gitura connect [--code | --callback-port N] URL`.
func runConnect(args []string) error {
	fs := flag.NewFlagSet("gitura connect", flag.ContinueOnError)
	port := fs.Int("callback-port", 0, "have the sign-in's browser come back to `port` N on 127.0.0.1, to forward it with ssh -L (default: a free port)")
	code := fs.Bool("code", false, "sign in with a code you paste here, from a browser on any computer (default over SSH without --callback-port)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: gitura connect [--code | --callback-port N] URL")
	}
	paste, err := remote.PasteFor(*code, *port)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server, err := app.LinkServer(ctx, fs.Arg(0), *port, paste)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "gitura: connected to %s\n", server)
	restartHint()
	return nil
}

// runDisconnect runs `gitura disconnect`.
func runDisconnect(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: gitura disconnect")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server, err := app.UnlinkServer(ctx)
	if server == "" && err == nil {
		fmt.Fprintln(os.Stderr, "gitura: not connected to a server")
		return nil
	}
	if server != "" {
		fmt.Fprintf(os.Stderr, "gitura: disconnected from %s\n", server)
		restartHint()
	}
	return err
}

// restartHint tells the user to restart a running app, which reads the server setting only at startup.
func restartHint() {
	if path, err := agentsock.SocketPath(); err == nil && agentsock.Listening(path) {
		fmt.Fprintln(os.Stderr, "gitura: restart the app to see the change")
	}
}

// runMCPBridge relays to the running app, or, with none running, serves agents itself, so posting to the inbox
// from a scheduled run never opens a window.
func runMCPBridge() error {
	path, err := agentsock.SocketPath()
	if err != nil {
		return err
	}
	if agentsock.Listening(path) {
		return agentsock.Bridge(path, os.Stdin, os.Stdout, agentsock.LaunchApp, 30*time.Second)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	web, err := bootstrap.NewDesktop(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = web.Close() }()
	return app.ServeLocalMCP(ctx, web, os.Stdin, os.Stdout, func(args ...string) error {
		_, err := agentsock.StartApp(args...)
		return err
	})
}

// launchApp starts the app unless it runs already, which then shows what an agent started through its events.
var launchApp = func() error {
	path, err := agentsock.SocketPath()
	if err != nil {
		return err
	}
	if agentsock.Listening(path) {
		return nil
	}
	_, err = agentsock.StartApp()
	return err
}

// localInbox opens the state database for `gitura inbox`; a running app picks a change up within a second.
func localInbox(ctx context.Context) (context.Context, inbox.Backend, func(), error) {
	web, err := bootstrap.NewDesktop(ctx, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx = web.Context(ctx)
	u, err := models.LocalUser(ctx)
	if err != nil {
		_ = web.Close()
		return nil, nil, nil, err
	}
	return ctx, inbox.Local(inbox.NewStore(u.ID)), func() { _ = web.Close() }, nil
}
