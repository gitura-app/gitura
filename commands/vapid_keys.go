package commands

import (
	"context"

	"github.com/SherClockHolmes/webpush-go"
	"go.laravel.com/console"
)

// VAPIDKeys prints a fresh key pair for web push.
type VAPIDKeys struct{}

// Name is the command's name.
func (*VAPIDKeys) Name() string { return "vapid:keys" }

// Description is what the command does.
func (*VAPIDKeys) Description() string {
	return "Print a new VAPID key pair for web push, as GITURA_VAPID_* env lines"
}

// Run prints the keys.
func (*VAPIDKeys) Run(_ context.Context, c *console.Console) error {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return err
	}
	c.Linef("GITURA_VAPID_PUBLIC_KEY=%s", public)
	c.Linef("GITURA_VAPID_PRIVATE_KEY=%s", private)
	return nil
}
