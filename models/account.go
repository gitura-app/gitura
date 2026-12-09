package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// seenEvery is how often a user's last_seen_at is written, at most.
const seenEvery = time.Hour

// Waitlisted reports whether the user is waiting for a place.
func (u User) Waitlisted() bool {
	return u.WaitlistedAt != nil
}

// TouchLastSeen records that u used the app now, unless that was recorded less than an hour ago.
func TouchLastSeen(ctx context.Context, u *User) error {
	now := date.Now(ctx)
	if u.LastSeenAt != nil && now.Sub(*u.LastSeenAt) < seenEvery {
		return nil
	}
	_, err := model.Query[User]().WhereEq("id", u.ID).Update(ctx, db.Values{"last_seen_at": now})
	return err
}

// AdmitWaitlisted lets the n users who have waited longest use the app, and returns how many it admitted.
func AdmitWaitlisted(ctx context.Context, n int) (int, error) {
	waiting, err := model.Query[User]().WhereNotNull("waitlisted_at").OrderBy("waitlisted_at").OrderBy("id").Limit(n).Get(ctx)
	if err != nil || len(waiting) == 0 {
		return 0, err
	}
	ids := make([]int64, len(waiting))
	for i, u := range waiting {
		ids[i] = u.ID
	}
	// An admitted user's idle days count from now, not from their last visit.
	_, err = model.Query[User]().WhereIn("id", ids).Update(ctx, db.Values{"waitlisted_at": nil, "last_seen_at": date.Now(ctx)})
	return len(ids), err
}

// IdleUsers returns the IDs of the GitHub users who haven't used the app since before.
func IdleUsers(ctx context.Context, before time.Time) ([]int64, error) {
	idle, err := model.Query[User]().WhereEq("local", false).WhereNull("waitlisted_at").Where("last_seen_at", "<", before).Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(idle))
	for i, u := range idle {
		ids[i] = u.ID
	}
	return ids, nil
}

// DeleteUser deletes the user with ID user, with every row they own and their sessions on every device.
func DeleteUser(ctx context.Context, user int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		// sessions.user_id has no foreign key, so its rows don't cascade.
		if _, err := db.Table("sessions").WhereEq("user_id", user).Delete(ctx); err != nil {
			return err
		}
		_, err := model.Query[User]().WhereEq("id", user).Delete(ctx)
		return err
	})
}
