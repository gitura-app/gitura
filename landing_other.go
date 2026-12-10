//go:build !purego || dev

package main

// landing is empty outside the server build, so the desktop builds without the landing submodule.
var landing []byte
