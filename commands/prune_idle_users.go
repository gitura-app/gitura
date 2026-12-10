package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/models"
	"app/services"
)

// PruneIdleUsers deletes the accounts nobody has used for GITURA_IDLE_DAYS, with all their data.
type PruneIdleUsers struct{}

// Name is the command's name.
func (*PruneIdleUsers) Name() string { return "users:prune-idle" }

// Description is what the command does.
func (*PruneIdleUsers) Description() string {
	return "Delete accounts nobody has used for GITURA_IDLE_DAYS, with all their data"
}

// Run deletes the idle accounts.
func (*PruneIdleUsers) Run(ctx context.Context, c *console.Console) error {
	days := services.From(ctx).Guards.IdleDays
	if days <= 0 {
		c.Info("GITURA_IDLE_DAYS is 0, so no account is deleted.")
		return nil
	}
	idle, err := models.IdleUsers(ctx, date.Now(ctx).AddDate(0, 0, -days))
	if err != nil {
		return err
	}
	for _, id := range idle {
		if err := models.DeleteUser(ctx, id); err != nil {
			return err
		}
	}
	c.Successf("Deleted %d idle accounts.", len(idle))
	return nil
}
