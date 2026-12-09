// Package models holds gitura's Laravel models.
package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// User is a GitHub account signed in to the server build, or the desktop build's one local user.
type User struct {
	ID int64 `json:"id"`
	// Local marks the desktop build's implicit user, who never signs in through a session.
	Local     bool   `json:"local" db:",default"`
	GitHubID  *int64 `json:"github_id" db:"github_id"`
	Login     string `json:"login" db:",default"`
	Name      string `json:"name" db:",default"`
	AvatarURL string `json:"avatar_url" db:",default"`
	// GitHubToken is nil until the user signs in to GitHub.
	GitHubToken   *crypt.Encrypted[social.Token] `json:"-" db:"github_token"`
	RememberToken *string                        `json:"-"`
	LastSeenAt    *time.Time                     `json:"last_seen_at"`
	CreatedAt     time.Time                      `json:"created_at"`
	UpdatedAt     time.Time                      `json:"updated_at"`
}

// AuthIdentifier returns the user's ID for the session.
func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

// AuthPassword returns "": users sign in through GitHub, never with a password.
func (u User) AuthPassword() string {
	return ""
}

// AuthRememberToken returns the token of the user's "remember me" cookie.
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

// CurrentUser returns the user signed in on ctx's request, or nil.
func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

// LocalUser returns the desktop build's local user, creating it on first use.
func LocalUser(ctx context.Context) (*User, error) {
	u, err := model.Query[User]().WhereEq("local", true).First(ctx)
	if err == nil {
		return &u, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}
	u = User{Local: true}
	if err := model.Create(ctx, &u); err != nil {
		return nil, err
	}
	return &u, nil
}
