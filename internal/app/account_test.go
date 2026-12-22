package app

import "github.com/google/go-github/v93/github"

// signInAs signs a in to client as login; "" leaves the login for GitHub to tell.
func signInAs(a *App, client *github.Client, login string) {
	acc := &account{client: client}
	if login != "" {
		acc.login.Store(&login)
	}
	a.account.Store(acc)
}

func signedIn(client *github.Client) *App {
	a := &App{}
	signInAs(a, client, "")
	return a
}
