//go:build bridge

// Package main is the headless bridge build (-tags bridge): `gitura mcp [login] --server URL` and
// `gitura inbox --server URL` and nothing else, so it links neither Wails nor GTK and embeds neither the
// frontend nor the landing page.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"app/internal/inbox"
	"app/internal/model"
)

var errBridgeOnly = errors.New("gitura: this build runs only the remote bridge: gitura mcp [login] --server URL, or gitura inbox --server URL")

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "inbox" {
		os.Exit(runInbox(os.Args[2:], noLocalInbox))
	}
	if len(os.Args) < 2 || os.Args[1] != "mcp" {
		fmt.Fprintln(os.Stderr, errBridgeOnly)
		os.Exit(2)
	}
	if err := runMCP(os.Args[2:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runMCPBridge() error {
	return errBridgeOnly
}

// launchApp is nil: this build has no app to start.
var launchApp func() error

var errNoLocalInbox = errors.New("this build has no local inbox: pass --server URL or set " + inbox.ServerEnv)

// noLocalInbox is `gitura inbox` without a server, whose commands this build refuses, as it has no database.
func noLocalInbox(ctx context.Context) (context.Context, inbox.Backend, func(), error) {
	return ctx, noLocal{}, func() {}, nil
}

type noLocal struct{}

// PostItem refuses: this build has no local inbox.
func (noLocal) PostItem(context.Context, model.InboxPost) (string, error) { return "", errNoLocalInbox }

// ReplyItem refuses: this build has no local inbox.
func (noLocal) ReplyItem(context.Context, string, inbox.AgentMessage) (string, error) {
	return "", errNoLocalInbox
}

// CloseItem refuses: this build has no local inbox.
func (noLocal) CloseItem(context.Context, string, string) (string, error) { return "", errNoLocalInbox }

// ListItems refuses: this build has no local inbox.
func (noLocal) ListItems(context.Context, inbox.ListFilter) ([]model.InboxItem, error) {
	return nil, errNoLocalInbox
}
