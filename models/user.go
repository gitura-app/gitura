// Package models holds gitura's Laravel models.
package models

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/keyring"
	imodel "app/internal/model"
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
	GitHubToken *crypt.Encrypted[social.Token] `json:"-" db:"github_token"`
	// Preferences is nil until a server user changes one; desktop users keep theirs in settings.toml.
	Preferences   *db.JSON[Preferences] `json:"-"`
	RememberToken *string               `json:"-"`
	LastSeenAt    *time.Time            `json:"last_seen_at"`
	// WaitlistedAt is when the user joined the waitlist, or nil once they may use the app.
	WaitlistedAt *time.Time `json:"waitlisted_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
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

// Preferences are a server user's settings; the desktop keeps the same ones in settings.toml.
type Preferences struct {
	IgnoredCommenters []imodel.IgnoredCommenterDTO `json:"ignored_commenters"`
	// IgnoredPRs are the repositories ("owner/repo") and pull requests ("owner/repo#12") the PR list hides.
	IgnoredPRs []string `json:"ignored_prs"`
	// Keybindings maps a shortcut action id to a KeyboardEvent.key value.
	Keybindings map[string]string    `json:"keybindings"`
	Appearance  imodel.AppearanceDTO `json:"appearance"`
	// Toggles maps an on/off preference id to its value.
	Toggles map[string]bool `json:"toggles"`
}

// SignInGitHub finds the user of a GitHub profile by GitHub ID, never by email, creating it on first sign-in, and
// stores the profile's details and token. A new user who finds maxUsers active users (0 is no cap) joins the
// waitlist; a waitlisted user's token is not stored, since they can't use the app yet.
func SignInGitHub(ctx context.Context, profile *social.Profile, maxUsers int) (*User, error) {
	id, err := strconv.ParseInt(profile.ID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("auth: GitHub user ID %q: %w", profile.ID, err)
	}
	var u User
	err = db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"login": profile.Nickname, "name": profile.Name, "avatar_url": profile.Avatar}
		known, err := model.Query[User]().WhereEq("github_id", id).First(ctx)
		switch {
		case err == nil && known.Waitlisted():
		case err == nil:
			values["github_token"], values["last_seen_at"] = profile.Token, date.Now(ctx)
		case !db.IsNotFound(err):
			return err
		default:
			if err := admitOrWaitlist(ctx, values, profile.Token, maxUsers); err != nil {
				return err
			}
		}
		u, _, err = model.UpdateOrCreate[User](ctx, db.Values{"github_id": id}, values)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// admitOrWaitlist sets a new user's values: their token when there is room for them, else the waitlist.
func admitOrWaitlist(ctx context.Context, values db.Values, token social.Token, maxUsers int) error {
	if maxUsers > 0 {
		active, err := model.Query[User]().WhereEq("local", false).WhereNull("waitlisted_at").Count(ctx)
		if err != nil {
			return err
		}
		if active >= maxUsers {
			values["waitlisted_at"] = date.Now(ctx)
			return nil
		}
	}
	values["github_token"], values["last_seen_at"] = token, date.Now(ctx)
	return nil
}

// SaveGitHubToken stores user's GitHub token, or clears it when token is nil.
func SaveGitHubToken(ctx context.Context, user int64, token *social.Token) error {
	var value any
	if token != nil {
		value = *token
	}
	_, err := model.Query[User]().WhereEq("id", user).Update(ctx, db.Values{"github_token": value})
	return err
}

// GitHubToken returns user's GitHub token, or nil when the user has none.
func GitHubToken(ctx context.Context, user int64) (*social.Token, error) {
	u, err := model.Find[User](ctx, user)
	if err != nil {
		return nil, err
	}
	if u.GitHubToken == nil {
		return nil, nil
	}
	return &u.GitHubToken.Value, nil
}

// MoveKeyringToken moves the token an older desktop version kept in the keyring k into the local user's column.
// The keyring entry is deleted only once the column holds the token, so a failed write loses nothing.
func MoveKeyringToken(ctx context.Context, k keyring.Store) error {
	u, err := LocalUser(ctx)
	if err != nil || u.GitHubToken != nil {
		return err
	}
	token, err := keyring.LegacyToken(k)
	if err != nil || token == "" {
		return err
	}
	if err := SaveGitHubToken(ctx, u.ID, &social.Token{Access: token}); err != nil {
		return fmt.Errorf("auth: save the GitHub token: %w", err)
	}
	return keyring.DeleteLegacyToken(k)
}

// UserPreferences returns user's preferences, empty until the user changes one.
func UserPreferences(ctx context.Context, user int64) (Preferences, error) {
	u, err := model.Find[User](ctx, user)
	if err != nil || u.Preferences == nil {
		return Preferences{}, err
	}
	return u.Preferences.V, nil
}

// UpdatePreferences applies fn to user's preferences and saves the result. The row stays locked from the read to
// the write, so a concurrent update can't save over this one with what it read before.
func UpdatePreferences(ctx context.Context, user int64, fn func(*Preferences)) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		u, err := model.Query[User]().LockForUpdate().Find(ctx, user)
		if err != nil {
			return err
		}
		var p Preferences
		if u.Preferences != nil {
			p = u.Preferences.V
		}
		fn(&p)
		_, err = model.Query[User]().WhereEq("id", user).Update(ctx, db.Values{"preferences": db.NewJSON(p)})
		return err
	})
}
