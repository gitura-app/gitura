package oauth

import (
	"errors"
	"strconv"
	"time"

	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/model"
	"app/models"
)

// SignIns lists the agents the user signed in to MCP, newest first.
func SignIns(r *web.Request) *web.Response {
	tokens, names, err := models.MCPSignIns(r, r.User[models.User]().ID)
	if err != nil {
		return ui.Fail(err)
	}
	out := make([]model.MCPSignIn, len(tokens))
	for i, t := range tokens {
		out[i] = model.MCPSignIn{ID: t.ID, ClientName: names[t.ClientID], CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339)}
		if t.LastUsedAt != nil {
			out[i].LastUsedAt = t.LastUsedAt.UTC().Format(time.RFC3339)
		}
	}
	return web.JSON(out)
}

// RevokeSignIn signs an agent out: its tokens stop working at once.
func RevokeSignIn(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("signin"), 10, 64)
	if err != nil {
		return ui.Fail(errors.New("notfound: no such sign-in"))
	}
	found, err := models.RevokeMCPSignIn(r, r.User[models.User]().ID, id)
	if err == nil && !found {
		err = errors.New("notfound: no such sign-in")
	}
	return ui.Done(err)
}
