package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"app/internal/inbox"
	"app/internal/keyring"
	"app/internal/remote"
)

// runInbox runs `gitura inbox [--server URL | --local] <command>`: against the gitura server --server,
// GITURA_SERVER or settings.toml (the one the app follows) names, else against local, this machine's
// database, which opens it.
func runInbox(args []string, local func(context.Context) (context.Context, inbox.Backend, func(), error)) int {
	def := os.Getenv(inbox.ServerEnv)
	if def == "" {
		followed, err := followedServer()
		if err != nil {
			fmt.Fprintf(os.Stderr, "gitura inbox: %v\n", err)
			return 1
		}
		def = followed
	}
	server, rest, code := inbox.Target(args, def, os.Stderr)
	if code >= 0 {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var b inbox.Backend
	if server == "" {
		c, lb, done, err := local(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gitura inbox: %v\n", err)
			return 1
		}
		defer done()
		ctx, b = c, lb
	} else {
		endpoint, err := remote.Endpoint(server)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gitura inbox: %v\n", err)
			return 2
		}
		keys, err := keyring.SignInStore(endpoint, false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gitura inbox: %v\n", err)
			return 1
		}
		rb := remote.NewInbox(endpoint, keys)
		defer func() { _ = rb.Close() }()
		b = rb
	}
	return inbox.RunCLI(ctx, b, rest, os.Stdin, os.Stdout, os.Stderr)
}
