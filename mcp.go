package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"app/internal/keyring"
	"app/internal/remote"
	"app/internal/settings"
)

var errNeedsServer = errors.New("gitura mcp: login, --callback-port and --sign-in-file need --server, or a server the app follows (gitura connect or Settings → Server)")

// mcpOptions are the flags `gitura mcp` and `gitura mcp login` share.
type mcpOptions struct {
	server     string
	port       int
	signInFile bool
}

func mcpFlags(name string) (*flag.FlagSet, *mcpOptions) {
	fs, o := flag.NewFlagSet(name, flag.ContinueOnError), &mcpOptions{}
	fs.StringVar(&o.server, "server", "", "relay to the gitura server at `URL`, signing in through the browser on first use (default: the server in settings.toml, which the app follows)")
	fs.IntVar(&o.port, "callback-port", 0, "have the sign-in's browser come back to `port` N on 127.0.0.1, to forward it with ssh -L (default: a free port)")
	fs.BoolVar(&o.signInFile, "sign-in-file", false, "keep the sign-in in ${XDG_STATE_HOME:-~/.local/state}/gitura even when a Secret Service is reachable")
	return fs, o
}

func parseMCP(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s: unexpected argument %q", fs.Name(), fs.Arg(0))
	}
	return nil
}

// runMCP runs `gitura mcp [--server URL] [--callback-port N] [--sign-in-file]` or `gitura mcp login`. Without
// --server it relays to the server settings.toml names, the one the app follows, when it names one.
func runMCP(args []string) error {
	if len(args) > 0 && args[0] == "login" {
		return runMCPLogin(args[1:])
	}
	fs, o := mcpFlags("gitura mcp")
	if err := parseMCP(fs, args); err != nil {
		return err
	}
	server, followed, err := mcpDestination(o.server)
	if err != nil {
		return err
	}
	if server == "" {
		if o.port != 0 || o.signInFile {
			return errNeedsServer
		}
		return runMCPBridge()
	}
	return runRemoteMCP(server, o.port, o.signInFile, appOpener(server, followed))
}

// runMCPLogin runs `gitura mcp login [--server URL] [--code | --callback-port N] [--sign-in-file]`, which only
// signs the remote bridge in, for a later `gitura mcp`.
func runMCPLogin(args []string) error {
	fs, o := mcpFlags("gitura mcp login")
	code := fs.Bool("code", false, "sign in with a code you paste here, from a browser on any computer (default over SSH without --callback-port)")
	if err := parseMCP(fs, args); err != nil {
		return err
	}
	server, _, err := mcpDestination(o.server)
	if err != nil {
		return err
	}
	if server == "" {
		return errNeedsServer
	}
	paste, err := remote.PasteFor(*code, o.port)
	if err != nil {
		return err
	}
	return loginMCP(server, o.port, o.signInFile, paste)
}

// mcpDestination returns the server `gitura mcp` relays to, explicit else the followed one, and the followed one;
// settings.toml failing to load is an error only when explicit is "".
func mcpDestination(explicit string) (dest, followed string, err error) {
	followed, err = followedServer()
	if explicit != "" {
		return explicit, followed, nil
	}
	return followed, followed, err
}

// followedServer returns the gitura server settings.toml names, which the app follows; "" when none, or when
// settings.toml can't be read, which the error says.
func followedServer() (string, error) {
	cfg, err := settings.Load()
	if err != nil {
		return "", err
	}
	return cfg.Server, nil
}

// appOpener returns what brings up the app after an agent starts a guided review or design grill on server: it
// starts the app when this build has one and it follows server, so it shows them; nil otherwise.
func appOpener(server, followed string) func() {
	if launchApp == nil || followed == "" {
		return nil
	}
	a, errA := remote.ServerURL(server)
	b, errB := remote.ServerURL(followed)
	if errA != nil || errB != nil || a != b {
		return nil
	}
	return func() {
		if err := launchApp(); err != nil {
			fmt.Fprintf(os.Stderr, "gitura: could not start the app to show it: %v\n", err)
		}
	}
}

// loginMCP signs the remote bridge in to server.
func loginMCP(server string, port int, signInFile bool, paste *remote.Paste) error {
	endpoint, err := remote.Endpoint(server)
	if err != nil {
		return err
	}
	keys, err := keyring.SignInStore(endpoint, signInFile)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := remote.SignIn(ctx, endpoint, keys, remote.OpenBrowser, port, paste); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "gitura: signed in to %s\n", endpoint)
	return nil
}

// runRemoteMCP runs the remote bridge to server; opened runs after an agent starts a guided review or design grill.
func runRemoteMCP(server string, port int, signInFile bool, opened func()) error {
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
	return remote.Run(ctx, runs, endpoint, os.Stdin, os.Stdout, keys, remote.OpenBrowser, port, opened)
}
