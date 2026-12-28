package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// pastedRedirectURI asks the server to show the code instead of redirecting to it; keep in step with
// oauth.PastedRedirectURI.
const pastedRedirectURI = "urn:ietf:wg:oauth:2.0:oob"

// Paste has a sign-in finish with a code the user copies from the browser, which may be on another computer,
// into this terminal.
type Paste struct {
	// In is where the user pastes the code, and Out where the link and the prompt go.
	In  io.Reader
	Out io.Writer
	// Required fails the sign-in on a server too old to show a code, which otherwise falls back to the browser
	// coming back to this computer.
	Required bool
}

// PasteFor returns how a terminal command signs in: with a pasted code when the user passed --code, or over SSH
// unless they passed --callback-port; nil has the browser come back to this computer.
func PasteFor(code bool, callbackPort int) (*Paste, error) {
	if code && callbackPort != 0 {
		return nil, errors.New("--code needs no port: pass either --code or --callback-port")
	}
	if !code && (callbackPort != 0 || os.Getenv("SSH_CONNECTION") == "") {
		return nil, nil
	}
	return &Paste{In: os.Stdin, Out: os.Stderr, Required: code}, nil
}

// usePaste reports whether to sign in with a pasted code on the server asm describes.
func (s *signIn) usePaste(ctx context.Context, asm *oauthex.AuthServerMeta) (bool, error) {
	if s.paste == nil {
		return false, nil
	}
	ok, err := s.showsCodes(ctx, asm.Issuer)
	if err != nil {
		return false, fmt.Errorf("sign-in: %w", err)
	}
	if !ok && s.paste.Required {
		return false, fmt.Errorf("sign-in: %s is too old to show a sign-in code; upgrade it, or use --callback-port instead of --code", asm.Issuer)
	}
	return ok, nil
}

// showsCodes reads whether issuer can show a code to paste from its metadata, where the field is gitura's own.
func (s *signIn) showsCodes(ctx context.Context, issuer string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(issuer, "/")+"/.well-known/oauth-authorization-server", nil)
	if err != nil {
		return false, err
	}
	res, err := s.http.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, nil
	}
	var meta struct {
		PastedCode bool `json:"gitura_pasted_code_supported"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&meta)
	return meta.PastedCode, err
}

// pasteCode has the user open the consent page in any browser and paste the code it shows, until one works.
func (s *signIn) pasteCode(ctx context.Context, asm *oauthex.AuthServerMeta, clientID, resource string) (*oauth2.Token, error) {
	cfg := oauthConfig(asm, clientID, pastedRedirectURI)
	verifier := oauth2.GenerateVerifier()
	link := cfg.AuthCodeURL("", s.authParams(verifier, resource)...)
	if err := s.checkClient(ctx, link); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, signInWait)
	defer cancel()
	_, _ = fmt.Fprintf(s.paste.Out, "gitura: open this link in a browser on any computer:\n  %s\ngitura: after you allow it, paste the code it shows here: ", link)
	in := bufio.NewReader(s.paste.In)
	for {
		code, err := readCode(ctx, in)
		if err != nil {
			return nil, err
		}
		tok, err := cfg.Exchange(context.WithValue(ctx, oauth2.HTTPClient, s.http), code, exchangeParams(verifier, resource)...)
		if re, ok := errors.AsType[*oauth2.RetrieveError](err); !ok || re.ErrorCode != "invalid_grant" {
			return tok, err
		}
		_, _ = fmt.Fprint(s.paste.Out, "gitura: that code didn't work. Open the link again for a new one, then paste it here: ")
	}
}

// checkClient asks for the consent page as a guest, to learn that the server lost this client: with no redirect
// to this computer, the browser can't bring that answer back.
func (s *signIn) checkClient(ctx context.Context, link string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return fmt.Errorf("sign-in: %w", err)
	}
	client := *s.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sign-in: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return errInvalidClient
	case res.StatusCode >= http.StatusBadRequest:
		return fmt.Errorf("sign-in: the server answered %s", res.Status)
	}
	return nil
}

// readCode returns the next line of in that isn't blank, or an error when in or ctx ends first.
func readCode(ctx context.Context, in *bufio.Reader) (string, error) {
	type result struct {
		code string
		err  error
	}
	got := make(chan result, 1)
	go func() {
		for {
			line, err := in.ReadString('\n')
			if code := strings.TrimSpace(line); code != "" {
				got <- result{code: code}
				return
			}
			if err != nil {
				got <- result{err: fmt.Errorf("sign-in: no code was pasted: %w", err)}
				return
			}
		}
	}()
	select {
	case r := <-got:
		return r.code, r.err
	case <-ctx.Done():
		return "", fmt.Errorf("sign-in: no code was pasted: %w", ctx.Err())
	}
}
