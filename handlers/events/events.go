// Package events streams the server build's change events to the signed-in user's browser tab.
package events

import (
	"net/http"

	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// Stream sends the signed-in user's events as server-sent events until the tab closes. The desktop window
// gets Wails events instead, so it has no stream.
func Stream(r *web.Request) *web.Response {
	hub := services.From(r).Live
	if hub == nil {
		return web.Abort(http.StatusNotFound)
	}
	events, stop := hub.Subscribe(r.User[models.User]().ID)
	return web.StreamEvents(func(send func(web.Event) error) error {
		defer stop()
		for {
			select {
			case <-r.Done():
				return nil
			case e := <-events:
				if err := send(web.Event{Name: e.Name, Data: e.Data}); err != nil {
					return err
				}
			}
		}
	})
}
