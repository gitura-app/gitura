package feature_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/laraveltest"

	"app/handlers/oauth"
	"app/internal/inbox"
	"app/models"
	"app/tests"
)

const (
	verifier = "a-verifier-long-enough-for-pkce-0123456789-abcdef"
	redirect = "http://127.0.0.1/callback"
)

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// registerClient registers an MCP client and returns its ID.
func registerClient(t *testing.T, c *laraveltest.Client) string {
	t.Helper()
	res := c.PostJSON("/oauth/register", map[string]any{"client_name": "Claude Code", "redirect_uris": []string{redirect}}).AssertCreated()
	var out struct {
		ClientID string `json:"client_id"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Body), &out))
	return out.ClientID
}

func authorizeParams(client, redirectURI string) url.Values {
	return url.Values{
		"response_type": {"code"}, "client_id": {client}, "redirect_uri": {redirectURI},
		"code_challenge": {challenge(verifier)}, "code_challenge_method": {"S256"}, "state": {"xyz"},
	}
}

// approve has user allow client and returns the redirect the agent gets.
func approve(t *testing.T, c *laraveltest.Client, user *models.User, client, redirectURI string) *url.URL {
	t.Helper()
	form := authorizeParams(client, redirectURI)
	form.Set("decision", "allow")
	res := c.ActingAs(user).WithoutRedirects().Post("/oauth/authorize", form).AssertStatus(http.StatusFound)
	loc, err := url.Parse(res.Header.Get("Location"))
	require.NoError(t, err)
	return loc
}

// codeFor has user allow client and returns the code.
func codeFor(t *testing.T, c *laraveltest.Client, user *models.User, client string) string {
	t.Helper()
	loc := approve(t, c, user, client, redirect)
	require.Equal(t, "xyz", loc.Query().Get("state"))
	code := loc.Query().Get("code")
	require.NotEmpty(t, code)
	return code
}

type tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
}

func exchange(t *testing.T, c *laraveltest.Client, form url.Values) (int, tokens) {
	t.Helper()
	res := c.Post("/oauth/token", form)
	var out tokens
	require.NoError(t, json.Unmarshal([]byte(res.Body), &out), res.Body)
	return res.Status, out
}

func codeForm(client, code, redirectURI, v string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "code": {code}, "redirect_uri": {redirectURI}, "code_verifier": {v}}
}

// signIn runs MCP sign-in for user and returns the agent's tokens.
func signIn(t *testing.T, c *laraveltest.Client, user *models.User) (string, tokens) {
	t.Helper()
	client := registerClient(t, c)
	status, tok := exchange(t, c, codeForm(client, codeFor(t, c, user, client), redirect, verifier))
	require.Equal(t, http.StatusOK, status, tok.Error)
	return client, tok
}

// toolResult is a tools/call result.
type toolResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
	Structured struct {
		ReviewID string `json:"review_id"`
	} `json:"structuredContent"`
}

func (r toolResult) text() string {
	if len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].Text
}

// callTool calls an MCP tool with token and returns the HTTP status and the tool's result.
func callTool(t *testing.T, c *laraveltest.Client, token, name string, args any) (int, toolResult) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := c.Do(req)
	if res.Status != http.StatusOK {
		return res.Status, toolResult{}
	}
	data := res.Body
	if i := strings.Index(data, "data: "); i >= 0 {
		data = strings.TrimSpace(strings.SplitN(data[i+len("data: "):], "\n", 2)[0])
	}
	var out struct {
		Result toolResult `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(data), &out), res.Body)
	return res.Status, out.Result
}

func TestMCP_NoToken_Returns401PointingAtResourceMetadata(t *testing.T) {
	c := tests.New(t)
	status, _ := callTool(t, c, "", "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)

	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
	res := c.Do(req)
	assert.Contains(t, res.Header.Get("WWW-Authenticate"), `resource_metadata="http://example.com/.well-known/oauth-protected-resource/mcp"`)
	c.GetJSON("/.well-known/oauth-protected-resource/mcp").AssertOK().
		AssertJSONPath("resource", "http://example.com/mcp").
		AssertJSONPath("authorization_servers.0", "http://example.com")
	c.GetJSON("/.well-known/oauth-authorization-server").AssertOK().
		AssertJSONPath("token_endpoint", "http://example.com/oauth/token").
		AssertJSONPath("code_challenge_methods_supported.0", "S256")
}

func TestMCP_AgentPostsInboxItem_OnlyItsUserSeesIt(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	_, tok := signIn(t, c, alice)

	status, result := callTool(t, c, tok.AccessToken, "post_inbox_item", map[string]any{"source": "Nightly", "title": "Approve deploy"})
	require.Equal(t, http.StatusOK, status)
	require.False(t, result.IsError, result.text())

	c.ActingAs(alice).GetJSON("/ui/inbox/items").AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.title", "Approve deploy")
	c.ActingAs(bob).GetJSON("/ui/inbox/items").AssertOK().AssertJSONCount("", 0)
	items, err := inbox.NewStore(bob.ID).List(c.Context(), inbox.ListFilter{})
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestMCP_ServerSideParameters_Refused(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)

	cases := map[string]struct {
		tool string
		args map[string]any
		want string
	}{
		"reply_command": {"post_inbox_item", map[string]any{"source": "S", "title": "T", "reply_command": map[string]any{"argv": []string{"cat"}}}, "reply_command is not available"},
		"html_path":     {"set_visual", map[string]any{"grill_id": "g", "html_path": "/etc/passwd"}, "html_path is not available"},
		"tour_path":     {"start_review", map[string]any{"tour_path": "/etc/passwd"}, "tour_path is not available"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			status, result := callTool(t, c, tok.AccessToken, tc.tool, tc.args)
			require.Equal(t, http.StatusOK, status)
			assert.True(t, result.IsError)
			assert.Contains(t, result.text(), tc.want)
		})
	}
	c.ActingAs(alice).GetJSON("/ui/inbox/items").AssertOK().AssertJSONCount("", 0)
}

func TestMCP_LongWait_CappedAtTheServersMaximum(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"GITURA_MCP_MAX_WAIT_SECONDS": "1"}))
	_, tok := signIn(t, c, githubUser(t, c, 1, "alice"))

	start := time.Now()
	status, result := callTool(t, c, tok.AccessToken, "wait_for_inbox_events", map[string]any{"after_seq": 0, "timeout_seconds": 300})
	require.Equal(t, http.StatusOK, status)
	require.False(t, result.IsError, result.text())
	assert.Less(t, time.Since(start), 10*time.Second)
}

func TestMCP_StartReviewInline_OpensItForTheUser(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)

	tour := `{"version":1,"title":"Shared tour","stops":[{"id":"one","title":"One","pr":"o/r#1"}]}`
	status, result := callTool(t, c, tok.AccessToken, "start_review", map[string]any{"tour_json": tour})
	require.Equal(t, http.StatusOK, status)
	require.False(t, result.IsError, result.text())
	id := result.Structured.ReviewID
	require.NotEmpty(t, id)

	c.ActingAs(alice).PostJSON("/ui/guides/take-open", nil).AssertOK().AssertJSON(id)
}

func TestOAuthRegister_DisallowedRedirectURI_Rejected(t *testing.T) {
	c := tests.New(t)
	for _, uri := range []string{"http://evil.example/cb", "javascript:alert(1)", "https://ok.example/cb#frag", "data:text/html,x"} {
		c.PostJSON("/oauth/register", map[string]any{"redirect_uris": []string{uri}}).
			AssertStatus(http.StatusBadRequest).AssertJSONPath("error", "invalid_redirect_uri")
	}
	c.PostJSON("/oauth/register", map[string]any{"redirect_uris": []string{}}).AssertStatus(http.StatusBadRequest)
}

func TestOAuthAuthorize_Guest_SignsInFirst(t *testing.T) {
	c := tests.New(t)
	client := registerClient(t, c)
	c.WithoutRedirects().Get("/oauth/authorize?" + authorizeParams(client, redirect).Encode()).
		AssertRedirect("/auth/github/redirect")
}

func TestOAuthAuthorize_SignedIn_ShowsConsentNamingTheClient(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	c.ActingAs(alice).Get("/oauth/authorize?"+authorizeParams(client, redirect).Encode()).
		AssertOK().AssertSee("Allow Claude Code to use gitura as @alice?").
		AssertHeader("X-Frame-Options", "DENY")
}

func TestOAuthAuthorize_UnknownClientOrRedirect_ShowsErrorWithoutRedirect(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)

	c.ActingAs(alice).WithoutRedirects().Get("/oauth/authorize?" + authorizeParams("no-such-client", "https://evil.example/cb").Encode()).
		AssertStatus(http.StatusBadRequest).AssertHeaderMissing("Location")
	c.ActingAs(alice).WithoutRedirects().Get("/oauth/authorize?" + authorizeParams(client, "https://evil.example/cb").Encode()).
		AssertStatus(http.StatusBadRequest).AssertHeaderMissing("Location")
	form := authorizeParams(client, "http://127.0.0.1/other")
	form.Set("decision", "allow")
	c.ActingAs(alice).WithoutRedirects().Post("/oauth/authorize", form).AssertStatus(http.StatusBadRequest)
}

func TestOAuthAuthorize_UnknownClientOnLoopback_RedirectsInvalidClient(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")

	res := c.ActingAs(alice).WithoutRedirects().Get("/oauth/authorize?" + authorizeParams("no-such-client", "http://127.0.0.1:4711/callback").Encode()).
		AssertStatus(http.StatusFound)
	loc, err := url.Parse(res.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:4711", loc.Host)
	assert.Equal(t, "invalid_client", loc.Query().Get("error"))
	assert.Equal(t, "xyz", loc.Query().Get("state"))
}

func TestOAuthAuthorize_PlainChallenge_ErrorGoesBackToClient(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	params := authorizeParams(client, redirect)
	params.Set("code_challenge_method", "plain")
	res := c.ActingAs(alice).WithoutRedirects().Get("/oauth/authorize?" + params.Encode()).AssertStatus(http.StatusFound)
	loc, err := url.Parse(res.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "invalid_request", loc.Query().Get("error"))
	assert.Equal(t, "xyz", loc.Query().Get("state"))
}

func TestOAuthAuthorize_Deny_SendsAccessDenied(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	form := authorizeParams(client, redirect)
	form.Set("decision", "deny")
	res := c.ActingAs(alice).WithoutRedirects().Post("/oauth/authorize", form).AssertStatus(http.StatusFound)
	assert.Contains(t, res.Header.Get("Location"), "error=access_denied")
}

func TestOAuthAuthorize_PastedCode_ShowsCodeThatExchanges(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	form := authorizeParams(client, oauth.PastedRedirectURI)
	c.ActingAs(alice).Get("/oauth/authorize?" + form.Encode()).AssertOK().AssertSee("or someone sent you this link, choose Deny")

	form.Set("decision", "allow")
	res := c.ActingAs(alice).WithoutRedirects().Post("/oauth/authorize", form).
		AssertOK().AssertHeader("Cache-Control", "no-store").AssertHeader("X-Frame-Options", "DENY")
	code := regexp.MustCompile(`gitura_ac_\w+`).FindString(res.Body)
	require.NotEmpty(t, code)
	status, tok := exchange(t, c, codeForm(client, code, oauth.PastedRedirectURI, verifier))
	assert.Equal(t, http.StatusOK, status, tok.Error)
}

func TestOAuthAuthorize_PastedCodeRefused_ShowsWhyWithoutCode(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	form := authorizeParams(registerClient(t, c), oauth.PastedRedirectURI)
	form.Set("decision", "deny")
	res := c.ActingAs(alice).WithoutRedirects().Post("/oauth/authorize", form).AssertOK().AssertSee("You didn’t allow this sign-in.")
	assert.NotContains(t, res.Body, "gitura_ac_")

	c.WithoutRedirects().Get("/oauth/authorize?" + authorizeParams("no-such-client", oauth.PastedRedirectURI).Encode()).
		AssertStatus(http.StatusUnauthorized)
}

func TestOAuthToken_LoopbackPortVaries_Accepted(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	withPort := "http://127.0.0.1:43123/callback"
	code := approve(t, c, alice, client, withPort).Query().Get("code")
	require.NotEmpty(t, code)

	status, tok := exchange(t, c, codeForm(client, code, withPort, verifier))
	assert.Equal(t, http.StatusOK, status, tok.Error)
}

func TestOAuthToken_WrongVerifier_InvalidGrantAndCodeSpent(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	code := codeFor(t, c, alice, client)

	status, tok := exchange(t, c, codeForm(client, code, redirect, verifier+"x"))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", tok.Error)
	status, _ = exchange(t, c, codeForm(client, code, redirect, verifier))
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestOAuthToken_MismatchedRedirectOrClient_InvalidGrant(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	other := registerClient(t, c)

	status, tok := exchange(t, c, codeForm(client, codeFor(t, c, alice, client), "http://127.0.0.1:9/callback", verifier))
	assert.Equal(t, "invalid_grant", tok.Error, status)
	status, tok = exchange(t, c, codeForm(other, codeFor(t, c, alice, client), redirect, verifier))
	assert.Equal(t, "invalid_grant", tok.Error, status)
}

func TestOAuthToken_ReusedCode_InvalidGrantAndSignInRevoked(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	code := codeFor(t, c, alice, client)
	status, first := exchange(t, c, codeForm(client, code, redirect, verifier))
	require.Equal(t, http.StatusOK, status)

	status, tok := exchange(t, c, codeForm(client, code, redirect, verifier))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", tok.Error)
	status, _ = callTool(t, c, first.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestOAuthToken_ExpiredCode_InvalidGrant(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	code := codeFor(t, c, alice, client)
	c.Travel(models.OAuthCodeTTL + time.Second)

	status, tok := exchange(t, c, codeForm(client, code, redirect, verifier))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", tok.Error)
}

func TestOAuthToken_Refresh_RotatesAndOldRefreshStops(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client, first := signIn(t, c, alice)
	refresh := url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {first.RefreshToken}}

	status, second := exchange(t, c, refresh)
	require.Equal(t, http.StatusOK, status, second.Error)
	assert.NotEqual(t, first.RefreshToken, second.RefreshToken)
	status, tok := exchange(t, c, refresh)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", tok.Error)

	status, _ = callTool(t, c, first.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)
	status, _ = callTool(t, c, second.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusOK, status)
}

func TestOAuthToken_ExpiredAccessToken_Returns401(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, tok := signIn(t, c, alice)
	c.Travel(models.OAuthAccessTTL + time.Second)

	status, _ := callTool(t, c, tok.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestOAuthRevoke_Token_StopsWorking(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client, tok := signIn(t, c, alice)

	c.Post("/oauth/revoke", url.Values{"client_id": {client}, "token": {tok.RefreshToken}}).AssertOK()
	status, _ := callTool(t, c, tok.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestMCPSignIns_RevokeInSettings_OnlyTheUsersOwn(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	_, tok := signIn(t, c, alice)

	res := c.ActingAs(alice).GetJSON("/ui/mcp/sign-ins").AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.client_name", "Claude Code")
	var list []struct {
		ID int64 `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Body), &list))
	id := list[0].ID

	c.ActingAs(bob).GetJSON("/ui/mcp/sign-ins").AssertOK().AssertJSONCount("", 0)
	c.ActingAs(bob).DeleteJSON("/ui/mcp/sign-ins/" + strconv.FormatInt(id, 10)).AssertNotFound()
	status, _ := callTool(t, c, tok.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusOK, status)

	c.ActingAs(alice).DeleteJSON("/ui/mcp/sign-ins/" + strconv.FormatInt(id, 10)).AssertNoContent()
	status, _ = callTool(t, c, tok.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestMCP_Desktop_NoEndpoint(t *testing.T) {
	c := tests.NewDesktop(t)
	c.GetJSON("/.well-known/oauth-authorization-server").AssertNotFound()
	c.GetJSON("/ui/mcp/sign-ins").AssertNotFound()
}
