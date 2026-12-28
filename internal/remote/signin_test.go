package remote

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

func TestSignIn_CallbackPort_BrowserComesBackToIt(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{}}
	port := freePort(t)
	var redirect string
	open := func(link string) error {
		u, err := url.Parse(link)
		if err != nil {
			return err
		}
		redirect = u.Query().Get("redirect_uri")
		return openWith(t)(link)
	}

	require.NoError(t, SignIn(context.Background(), f.URL+"/mcp", keys, open, port, nil))
	assert.Equal(t, fmt.Sprintf("http://127.0.0.1:%d/callback", port), redirect)
	v, err := keys.Get("com.gitura.app", "mcp-sign-in:"+f.URL+"/mcp")
	require.NoError(t, err)
	assert.Contains(t, v, `"client_id":"c1"`)

	require.NoError(t, SignIn(context.Background(), f.URL+"/mcp", keys, func(string) error {
		return errors.New("the browser must not open")
	}, port, nil), "signed in already")
	assert.Equal(t, 1, f.approvals)
}

func TestSignIn_CallbackPortTaken_ReturnsClearError(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port

	err = SignIn(context.Background(), f.URL+"/mcp", &memKeys{m: map[string]string{}}, func(string) error {
		return errors.New("the browser must not open")
	}, port, nil)
	require.ErrorContains(t, err, fmt.Sprintf("callback port %d is already in use", port))
}
