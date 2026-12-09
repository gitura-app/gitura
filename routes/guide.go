package routes

import (
	"time"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/guide"
)

// guides registers the guided review routes.
func guides(route *routing.Router) {
	route.Get("/guides", guide.Index)
	route.Post("/guides", guide.Store).Limits(web.Limits{Body: 4 << 20})
	route.Post("/guides/take-open", guide.TakeOpen)
	route.Get("/guides/effective-verdict", guide.EffectiveVerdict)
	route.Get("/guides/{guide}", guide.Show)
	route.Delete("/guides/{guide}", guide.Destroy)
	route.Post("/guides/{guide}/verdict", guide.SetVerdict)
	route.Post("/guides/{guide}/comment", guide.SetComment)
	route.Post("/guides/{guide}/messages", guide.PostMessage)
	route.Post("/guides/{guide}/inline-comments", guide.ReportInlineComments)
	route.Post("/guides/{guide}/finish", guide.Finish)
	route.Get("/guides/{guide}/export", guide.Export)
	// Looking for an earlier attempt and sending each get up to three quarters of guide.PostClaimTTL.
	route.Post("/guides/{guide}/publish", guide.Publish).Timeout(4 * time.Minute)
}
