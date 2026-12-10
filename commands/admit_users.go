package commands

import (
	"context"
	"fmt"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/models"
)

// AdmitUsers lets the users who have waited longest on the waitlist use the app.
type AdmitUsers struct{}

// Name is the command's name.
func (*AdmitUsers) Name() string { return "users:admit" }

// Description is what the command does.
func (*AdmitUsers) Description() string {
	return "Admit the users who have waited longest on the waitlist"
}

// Arguments takes how many users to admit.
func (*AdmitUsers) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "N", Description: "How many users to admit", Required: true}}
}

// Run admits the users.
func (*AdmitUsers) Run(ctx context.Context, c *console.Console) error {
	n, err := strconv.Atoi(c.Args[0])
	if err != nil || n < 1 {
		return fmt.Errorf("the count must be a whole number above 0, not %q", c.Args[0])
	}
	admitted, err := models.AdmitWaitlisted(ctx, n)
	if err != nil {
		return err
	}
	c.Successf("Admitted %d users.", admitted)
	return nil
}
