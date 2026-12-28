package remote

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func noBrowser(string) error { return errors.New("the browser must not open") }

func TestSignIn_PastedCode_AsksAgainUntilOneWorks(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	f.showsCodes = true
	keys := &memKeys{m: map[string]string{}}
	var out bytes.Buffer
	paste := &Paste{In: strings.NewReader("wrong\n\n  the-code \n"), Out: &out}

	require.NoError(t, SignIn(t.Context(), f.URL+"/mcp", keys, noBrowser, 0, paste))
	assert.Contains(t, out.String(), f.URL+"/authorize?")
	assert.Contains(t, out.String(), "that code didn’t work")
	v, err := keys.Get("com.gitura.app", "mcp-sign-in:"+f.URL+"/mcp")
	require.NoError(t, err)
	assert.Contains(t, v, `"access_token":"at"`)
}

func TestSignIn_PastedCodeClientLost_RegistersAgainBeforeAsking(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	f.showsCodes = true
	keys := &memKeys{m: map[string]string{"com.gitura.app/mcp-sign-in:" + f.URL + "/mcp": `{"client_id":"lost"}`}}
	var out bytes.Buffer

	require.NoError(t, SignIn(t.Context(), f.URL+"/mcp", keys, noBrowser, 0, &Paste{In: strings.NewReader("the-code"), Out: &out}))
	assert.Equal(t, 1, f.registrations)
	assert.Equal(t, 1, strings.Count(out.String(), "/authorize?"))
}

func TestSignIn_PastedCodeOnOldServer_FailsOnlyWhenRequired(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	keys := &memKeys{m: map[string]string{}}

	err := SignIn(t.Context(), f.URL+"/mcp", keys, noBrowser, 0, &Paste{In: strings.NewReader(""), Out: io.Discard, Required: true})
	require.ErrorContains(t, err, "too old to show a sign-in code")
	require.NoError(t, SignIn(t.Context(), f.URL+"/mcp", keys, openWith(t), 0, &Paste{In: strings.NewReader(""), Out: io.Discard}))
}

func TestSignIn_PasteEndsOrCancelled_ReturnsError(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newFakeServer(t)
	f.showsCodes = true
	keys := &memKeys{m: map[string]string{}}

	err := SignIn(t.Context(), f.URL+"/mcp", keys, noBrowser, 0, &Paste{In: strings.NewReader("\n"), Out: io.Discard})
	require.ErrorContains(t, err, "no code was pasted")

	ctx, cancel := context.WithCancel(t.Context())
	in, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close() })
	err = SignIn(ctx, f.URL+"/mcp", keys, noBrowser, 0, &Paste{In: in, Out: writerFunc(func(p []byte) (int, error) {
		cancel()
		return len(p), nil
	})})
	require.Error(t, err)
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestPasteFor_FlagsAndSSH_PickHowToSignIn(t *testing.T) {
	for _, tt := range []struct {
		name            string
		ssh             string
		code            bool
		port            int
		paste, required bool
	}{
		{name: "local"},
		{name: "local with --code", code: true, paste: true, required: true},
		{name: "SSH", ssh: "10.0.0.1 1 10.0.0.2 22", paste: true},
		{name: "SSH with --code", ssh: "10.0.0.1 1 10.0.0.2 22", code: true, paste: true, required: true},
		{name: "SSH with --callback-port", ssh: "10.0.0.1 1 10.0.0.2 22", port: 8765},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SSH_CONNECTION", tt.ssh)
			p, err := PasteFor(tt.code, tt.port)
			require.NoError(t, err)
			require.Equal(t, tt.paste, p != nil)
			if p != nil {
				assert.Equal(t, tt.required, p.Required)
			}
		})
	}
	_, err := PasteFor(true, 8765)
	assert.ErrorContains(t, err, "either --code or --callback-port")
}

func TestCodeCommand_EndpointWithShellCharacters_StaysOneArgument(t *testing.T) {
	agent := &signIn{endpoint: "https://gitura.example.com/mcp?a=1&b='x'"}
	assert.Equal(t, `gitura mcp login --code --server 'https://gitura.example.com/mcp?a=1&b='\''x'\'''`, agent.codeCommand())
	app := &signIn{endpoint: "https://gitura.example.com/api", scope: appScope}
	assert.Equal(t, `gitura connect --code 'https://gitura.example.com'`, app.codeCommand())
}
