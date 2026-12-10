//go:build bridge

// Package main is the headless bridge build (-tags bridge): `gitura mcp [login] --server URL` and nothing else,
// so it links neither Wails nor GTK and embeds neither the frontend nor the landing page.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

var errBridgeOnly = errors.New("gitura: this build runs only the remote bridge: gitura mcp [login] --server URL")

func main() {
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
