package oauth

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
)

// intendedKey is the session key Laravel's auth.RedirectIntended returns to after sign-in.
const intendedKey = "url.intended"

// authorizeRequest is an authorization request's parameters, sent again with the consent form.
type authorizeRequest struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	State               string `json:"state"`
	Resource            string `json:"resource"`
	Scope               string `json:"scope"`
	Decision            string `json:"decision"`
}

// checked is a request whose client and redirect URI are known good, so errors can go back to the client.
type checked struct {
	in     authorizeRequest
	client models.OAuthClient
}

// check validates in. A bad client or redirect URI is shown to the user (errPage), since redirecting to an
// unverified URI would make gitura an open redirector; anything else goes back to the client (errCode). An
// unknown client on a loopback redirect URI is told so (invalid_client), so a native agent that kept its client
// ID across a server's reset can register again: a loopback URI leaves the user's own machine for no one.
func check(r *web.Request, in authorizeRequest) (c checked, errPage *web.Response, errCode string) {
	client, errPage, errCode := findClient(r, in)
	if errPage != nil || errCode != "" {
		return checked{in: in}, errPage, errCode
	}
	if !redirectAllowed(client.RedirectURIs.V, in.RedirectURI) {
		return c, page(http.StatusBadRequest, "This sign-in link sends you to an address the agent didn't register. Start the sign-in again from your agent."), ""
	}
	c = checked{in: in, client: client}
	switch {
	case in.ResponseType != "code":
		return c, nil, "unsupported_response_type"
	case in.CodeChallengeMethod != "S256" || len(in.CodeChallenge) != 43:
		return c, nil, "invalid_request"
	case in.Resource != "" && in.Resource != Resource(r):
		return c, nil, "invalid_target"
	}
	return c, nil, ""
}

// findClient returns in's client, or what to answer when there is none.
func findClient(r *web.Request, in authorizeRequest) (models.OAuthClient, *web.Response, string) {
	client, err := models.FindOAuthClient(r, in.ClientID)
	switch {
	case db.IsNotFound(err) && loopbackHTTP(in.RedirectURI):
		return client, nil, "invalid_client"
	case db.IsNotFound(err):
		return client, page(http.StatusBadRequest, "This sign-in link has an unknown agent. Start the sign-in again from your agent."), ""
	case err != nil:
		return client, web.Fail(err), ""
	}
	return client, nil, ""
}

// back redirects to the client's redirect URI with params and the request's state.
func (c checked) back(params url.Values) *web.Response {
	if c.in.State != "" {
		params.Set("state", c.in.State)
	}
	u, err := url.Parse(c.in.RedirectURI)
	if err != nil {
		return page(http.StatusBadRequest, "The agent's address is not valid.")
	}
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	u.RawQuery = q.Encode()
	return web.Redirect(u.String())
}

// Authorize shows the signed-in user the consent page for an agent's sign-in; a guest signs in with GitHub
// first and comes back here.
func Authorize(r *web.Request) *web.Response {
	in, err := r.Query[authorizeRequest]()
	if err != nil {
		return page(http.StatusBadRequest, "This sign-in link is not valid. Start the sign-in again from your agent.")
	}
	c, errPage, code := check(r, in)
	if errPage != nil {
		return errPage
	}
	if code != "" {
		return c.back(url.Values{"error": {code}})
	}
	user := models.CurrentUser(r)
	if user == nil {
		r.Session().Put(intendedKey, r.FullURL())
		return web.Redirect("/auth/github/redirect")
	}
	return consent(r, c, user)
}

// Approve answers the consent form: Allow sends the agent a code, anything else tells it the user said no.
func Approve(r *web.Request) *web.Response {
	in, err := r.Bind[authorizeRequest]()
	if err != nil {
		return page(http.StatusBadRequest, "This sign-in form is not valid. Start the sign-in again from your agent.")
	}
	c, errPage, code := check(r, in)
	if errPage != nil {
		return errPage
	}
	if code != "" {
		return c.back(url.Values{"error": {code}})
	}
	user := models.CurrentUser(r)
	if user == nil {
		return page(http.StatusUnauthorized, "You're signed out. Start the sign-in again from your agent.")
	}
	if in.Decision != "allow" {
		return c.back(url.Values{"error": {"access_denied"}})
	}
	issued, err := models.IssueOAuthCode(r, user.ID, c.client.ID, in.RedirectURI, in.CodeChallenge, grantedScope(in.Scope))
	if err != nil {
		return web.Fail(err)
	}
	return c.back(url.Values{"code": {issued}, "iss": {Issuer(r)}})
}

// grantedScope is what a sign-in asking for scope gets: the desktop app's when it asks for "app", else an agent's,
// whatever else an MCP client asks for. Either comes with the pull requests the consent page names.
func grantedScope(scope string) string {
	if models.HasScope(scope, models.ScopeApp) {
		return models.ScopeApp + " " + models.ScopePRs
	}
	return models.ScopeMCP + " " + models.ScopePRs
}

var consentPage = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign in {{.Client}} · gitura</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:Canvas;color:CanvasText}
main{max-width:26rem;padding:1.5rem}
h1{font-size:1.25rem;margin:0 0 .75rem}
p{line-height:1.5;margin:0 0 .75rem;opacity:.85}
form{display:flex;gap:.5rem;margin-top:1.25rem}
button{font:inherit;padding:.5rem 1rem;border-radius:.375rem;border:1px solid GrayText;background:transparent;color:inherit;cursor:pointer}
button[value=allow]{background:#059669;border-color:#059669;color:#fff}
</style></head>
<body><main>
{{if .App}}<h1>Allow {{.Client}} to answer for you as {{.Login}}?</h1>
<p>{{.Client}} can then read your inbox, guided reviews and design grills, answer them as you do here, and post your guided reviews and the replies you approve to GitHub. Agents on that computer can also use gitura through <code>gitura mcp</code>, without signing in again, and read your pull requests and their comments, private repositories included. Only allow the gitura app on your own computer, never an agent.</p>
<p>After you choose, gitura sends you back to <strong>{{.Host}}</strong>. You can sign the app out in Settings.</p>
{{else}}<h1>Allow {{.Client}} to use gitura as {{.Login}}?</h1>
<p>{{.Client}} can then post to your inbox and start guided reviews and design grills, and read what you answer in them.</p>
<p>It can also read your pull requests and their comments, private repositories included, and propose replies. It can't post to GitHub: you post its replies, or discard them.</p>
<p>After you choose, gitura sends you back to <strong>{{.Host}}</strong>. You can sign the agent out in Settings.</p>
{{end}}
<form method="post" action="{{.Action}}">
<input type="hidden" name="_token" value="{{.Token}}">
{{range $k, $v := .Fields}}<input type="hidden" name="{{$k}}" value="{{$v}}">
{{end}}<button type="submit" name="decision" value="allow">Allow</button>
<button type="submit" name="decision" value="deny">Deny</button>
</form>
</main></body></html>`))

var messagePage = template.Must(template.New("message").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Agent sign-in · gitura</title>
<style>:root{color-scheme:light dark;font-family:system-ui,sans-serif}body{margin:0;min-height:100vh;display:grid;place-items:center;background:Canvas;color:CanvasText}main{max-width:26rem;padding:1.5rem;line-height:1.5}</style>
</head><body><main><p>{{.}}</p></main></body></html>`))

// page answers a message page with status, framed by no one.
func page(status int, message string) *web.Response {
	var b bytes.Buffer
	if err := messagePage.Execute(&b, message); err != nil {
		return web.Fail(err)
	}
	return noFrames(web.HTML(b.String()).WithStatus(status))
}

func consent(r *web.Request, c checked, user *models.User) *web.Response {
	host := c.in.RedirectURI
	if u, err := url.Parse(c.in.RedirectURI); err == nil && u.Host != "" {
		host = u.Host
	}
	in := c.in
	var b bytes.Buffer
	err := consentPage.Execute(&b, map[string]any{
		"Client": c.client.Name, "Login": "@" + user.Login, "Host": host, "Action": AuthorizePath, "Token": r.Session().Token(),
		"App": models.HasScope(in.Scope, models.ScopeApp),
		"Fields": map[string]string{
			"response_type": in.ResponseType, "client_id": in.ClientID, "redirect_uri": in.RedirectURI,
			"code_challenge": in.CodeChallenge, "code_challenge_method": in.CodeChallengeMethod,
			"state": in.State, "resource": in.Resource, "scope": in.Scope,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	return noFrames(web.HTML(b.String()))
}

// noFrames keeps the page out of frames, so another site can't trick a click on Allow.
func noFrames(res *web.Response) *web.Response {
	return res.WithHeader("X-Frame-Options", "DENY").WithHeader("Content-Security-Policy", "frame-ancestors 'none'")
}
