package routes

import (
	"go.laravel.com/routing"

	"app/handlers/grill"
)

// grillRoutes registers the design grill routes.
func grillRoutes(route *routing.Router) {
	route.Post("/grills/take-open", grill.TakeOpen)
	route.Get("/grills", grill.Index)
	route.Get("/grills/{grill}", grill.Show)
	route.Delete("/grills/{grill}", grill.Destroy)
	route.Post("/grills/{grill}/staged", grill.Stage)
	route.Delete("/grills/{grill}/staged/{action}", grill.Unstage)
	route.Delete("/grills/{grill}/questions/{question}/staged", grill.Discard)
	route.Post("/grills/{grill}/send", grill.Send)
	route.Post("/grills/{grill}/questions/{question}/ask", grill.Ask)
	route.Post("/grills/{grill}/questions/{question}/explore", grill.Explore)
	route.Post("/grills/{grill}/visualize", grill.Visualize)
	route.Put("/grills/{grill}/subagent", grill.Subagent)
}
