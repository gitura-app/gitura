//go:build purego && !dev && !bridge

package main

import _ "embed"

// landing is the gitura-app.github.io page the server build shows guests at /.
//
//go:embed landing/index.html
var landing []byte
