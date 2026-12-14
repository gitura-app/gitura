package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

// appSignIn runs the desktop app's sign-in (scope app) for user and returns its client and tokens.
func appSignIn(t *testing.T, c *laraveltest.Client, user *models.User) (string, tokens) {
	t.Helper()
	client := registerClient(t, c)
	form := authorizeParams(client, redirect)
	form.Set("scope", models.ScopeApp)
	form.Set("decision", "allow")
	res := c.ActingAs(user).WithoutRedirects().Post("/oauth/authorize", form).AssertStatus(http.StatusFound)
	loc, err := url.Parse(res.Header.Get("Location"))
	require.NoError(t, err)
	status, tok := exchange(t, c, codeForm(client, loc.Query().Get("code"), redirect, verifier))
	require.Equal(t, http.StatusOK, status, tok.Error)
	return client, tok
}

// callAPI sends a request with token to the /api route at path and returns the status and body.
func callAPI(t *testing.T, c *laraveltest.Client, token, method, path string, body any) (int, string) {
	t.Helper()
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		in = strings.NewReader(string(b))
	}
	req := httptest.NewRequest(method, "/api"+path, in)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := c.Do(req)
	return res.Status, res.Body
}

func TestAPI_AppToken_AnswersWhatAgentsPost(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, agent := signIn(t, c, alice)
	_, app := appSignIn(t, c, alice)
	it := postItem(t, c, alice.ID)

	status, body := callAPI(t, c, app.AccessToken, http.MethodGet, "/inbox/items", nil)
	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, "Approve deploy")

	status, body = callAPI(t, c, app.AccessToken, http.MethodPost, "/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"})
	require.Equal(t, http.StatusOK, status, body)

	for _, path := range []string{"/guides", "/grills", "/inbox/count"} {
		status, body = callAPI(t, c, app.AccessToken, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusOK, status, path+": "+body)
	}

	status, result := callTool(t, c, agent.AccessToken, "list_inbox_items", map[string]any{"status": "actioned"})
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, result.text(), it.ID, "the agent sees the app's answer")
}

func TestAPI_AgentToken_Unauthorized(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, agent := signIn(t, c, alice)
	it := postItem(t, c, alice.ID)

	cases := []struct{ method, path string }{
		{http.MethodGet, "/inbox/items"},
		{http.MethodPost, "/inbox/items/" + it.ID + "/respond"},
		{http.MethodPost, "/inbox/items/" + it.ID + "/dismiss"},
		{http.MethodGet, "/guides"},
		{http.MethodGet, "/grills"},
		{http.MethodGet, "/events"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			status, _ := callAPI(t, c, agent.AccessToken, tc.method, tc.path, map[string]string{"action_id": "go"})
			assert.Equal(t, http.StatusUnauthorized, status)
			status, _ = callAPI(t, c, "", tc.method, tc.path, nil)
			assert.Equal(t, http.StatusUnauthorized, status)
		})
	}
}

func TestMCP_AppToken_Unauthorized(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, app := appSignIn(t, c, alice)

	status, _ := callTool(t, c, app.AccessToken, "post_inbox_item", map[string]any{"source": "S", "title": "T"})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestAPI_OtherUsersItem_NotFound(t *testing.T) {
	c := tests.New(t)
	alice, bob := githubUser(t, c, 1, "alice"), githubUser(t, c, 2, "bob")
	_, app := appSignIn(t, c, bob)
	it := postItem(t, c, alice.ID)

	status, body := callAPI(t, c, app.AccessToken, http.MethodGet, "/inbox/items", nil)
	require.Equal(t, http.StatusOK, status)
	assert.NotContains(t, body, it.ID)
	status, _ = callAPI(t, c, app.AccessToken, http.MethodGet, "/inbox/items/"+it.ID, nil)
	assert.Equal(t, http.StatusNotFound, status)
	status, _ = callAPI(t, c, app.AccessToken, http.MethodPost, "/inbox/items/"+it.ID+"/respond", map[string]string{"action_id": "go"})
	assert.Equal(t, http.StatusNotFound, status)
}

func TestOAuthToken_RefreshAppScope_KeepsScope(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client, first := appSignIn(t, c, alice)

	status, second := exchange(t, c, url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {first.RefreshToken}})
	require.Equal(t, http.StatusOK, status, second.Error)

	status, _ = callAPI(t, c, second.AccessToken, http.MethodGet, "/inbox/items", nil)
	assert.Equal(t, http.StatusOK, status)
	status, _ = callTool(t, c, second.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestOAuthAuthorize_AppScope_ShowsAppConsent(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client := registerClient(t, c)
	q := authorizeParams(client, redirect)

	c.ActingAs(alice).Get("/oauth/authorize?" + q.Encode()).AssertOK().AssertSee("post to your inbox")
	q.Set("scope", models.ScopeApp)
	c.ActingAs(alice).Get("/oauth/authorize?" + q.Encode()).AssertOK().AssertSee("answer for you").AssertSee("never an agent")
}

// exchangeForm is a token exchange of subject for client.
func exchangeForm(client, subject string) url.Values {
	return url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "client_id": {client},
		"subject_token": {subject}, "subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
	}
}

func TestOAuthToken_ExchangeAppToken_MintsAgentSignIn(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, app := appSignIn(t, c, alice)
	bridge := registerClient(t, c)

	status, agent := exchange(t, c, exchangeForm(bridge, app.AccessToken))
	require.Equal(t, http.StatusOK, status, agent.Error)

	status, result := callTool(t, c, agent.AccessToken, "post_inbox_item", map[string]any{"source": "S", "title": "T"})
	require.Equal(t, http.StatusOK, status)
	assert.False(t, result.IsError, result.text())
	status, _ = callAPI(t, c, agent.AccessToken, http.MethodGet, "/inbox/items", nil)
	assert.Equal(t, http.StatusUnauthorized, status, "the minted sign-in is an agent's")

	status, refreshed := exchange(t, c, url.Values{"grant_type": {"refresh_token"}, "client_id": {bridge}, "refresh_token": {agent.RefreshToken}})
	require.Equal(t, http.StatusOK, status, refreshed.Error)
	status, _ = callTool(t, c, refreshed.AccessToken, "list_inbox_items", map[string]any{})
	assert.Equal(t, http.StatusOK, status)
}

func TestOAuthToken_ExchangeAgentToken_Refused(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	client, agent := signIn(t, c, alice)

	status, out := exchange(t, c, exchangeForm(client, agent.AccessToken))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", out.Error)
	status, out = exchange(t, c, exchangeForm(client, agent.RefreshToken))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_grant", out.Error)
}

func TestOAuthToken_ExchangeUnknownClient_InvalidClient(t *testing.T) {
	c := tests.New(t)
	alice := githubUser(t, c, 1, "alice")
	_, app := appSignIn(t, c, alice)

	status, out := exchange(t, c, exchangeForm("no-such-client", app.AccessToken))
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "invalid_client", out.Error)
	form := exchangeForm(registerClient(t, c), app.AccessToken)
	form.Del("subject_token_type")
	status, out = exchange(t, c, form)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_request", out.Error)
}
