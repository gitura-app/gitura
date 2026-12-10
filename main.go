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
	"app/internal/app"
	"app/internal/guide"
	"app/internal/inbox"
	"app/internal/keyring"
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
	switch {
	// `gitura mcp` is the stdio MCP server agents start; it relays to the running app, or with --server to a
	// gitura server.
	case len(args) >= 1 && args[0] == "mcp":
		if err := runMCP(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return true
			}
			log.Fatal(err)
		}
		return true
	// `gitura inbox` lets scripts post to and read the inbox without the app.
	case len(args) >= 1 && args[0] == "inbox":
		os.Exit(runInbox(args[1:]))
	}
	return false
}

// runMCP runs `gitura mcp [login] [--server URL] [--callback-port N] [--sign-in-file]`.
func runMCP(args []string) error {
	login := len(args) > 0 && args[0] == "login"
	if login {
		args = args[1:]
	}
	fs := flag.NewFlagSet("gitura mcp", flag.ContinueOnError)
	server := fs.String("server", "", "relay to the gitura server at `URL`, signing in through the browser on first use")
	port := fs.Int("callback-port", 0, "have the sign-in's browser come back to `port` N on 127.0.0.1, to forward it with ssh -L (default: a free port)")
	signInFile := fs.Bool("sign-in-file", false, "keep the sign-in in ${XDG_STATE_HOME:-~/.local/state}/gitura even when a Secret Service is reachable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("gitura mcp: unexpected argument %q", fs.Arg(0))
	}
	if *server == "" {
		if login || *port != 0 || *signInFile {
			return errors.New("gitura mcp: login, --callback-port and --sign-in-file need --server")
		}
		return runMCPBridge()
	}
	return runRemoteMCP(*server, *port, *signInFile, login)
}

// runRemoteMCP runs the remote bridge to server, or with login only signs in to it.
func runRemoteMCP(server string, port int, signInFile, login bool) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("gitura mcp: --callback-port %d is not a port", port)
	}
	endpoint, err := remote.Endpoint(server)
	if err != nil {
		return err
	}
	keys, err := keyring.SignInStore(endpoint, signInFile)
	if err != nil {
		return err
	}
	// The first signal ends the bridge once its inbox reply commands have run; a second stops them.
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	runs, kill := context.WithCancel(context.Background())
	defer kill()
	go func() {
		<-sigs
		stop()
		<-sigs
		kill()
	}()
	if login {
		if err := remote.SignIn(ctx, endpoint, keys, remote.OpenBrowser, port); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "gitura: signed in to %s\n", endpoint)
		return nil
	}
	return remote.Run(ctx, runs, endpoint, os.Stdin, os.Stdout, keys, remote.OpenBrowser, port)
}

// runMCPBridge relays to the running app, or, with none running, serves agents itself, so posting to the inbox
// from a scheduled run never opens a window.
func runMCPBridge() error {
	path, err := guide.SocketPath()
	if err != nil {
		return err
	}
	if guide.Listening(path) {
		return guide.Bridge(path, os.Stdin, os.Stdout, guide.LaunchApp, 30*time.Second)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	web, err := bootstrap.NewDesktop(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = web.Close() }()
	return app.ServeLocalMCP(ctx, web, os.Stdin, os.Stdout, func(args ...string) error {
		_, err := guide.StartApp(args...)
		return err
	})
}

// runInbox runs `gitura inbox` against the state database directly; a running app picks the change up within a second.
func runInbox(args []string) int {
	web, err := bootstrap.NewDesktop(context.Background(), nil)
	if err != nil {
		log.Print(err)
		return 1
	}
	defer func() { _ = web.Close() }()
	ctx := web.Context(context.Background())
	u, err := models.LocalUser(ctx)
	if err != nil {
		log.Print(err)
		return 1
	}
	return inbox.RunCLI(ctx, inbox.NewStore(u.ID), args, os.Stdin, os.Stdout, os.Stderr)
}
