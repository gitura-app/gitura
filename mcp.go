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
)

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
