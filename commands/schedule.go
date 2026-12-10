package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule runs the commands that keep the server build within its limits.
func Schedule(_ context.Context, s *schedule.Schedule) {
	s.Command("users:prune-idle").Daily()
}
