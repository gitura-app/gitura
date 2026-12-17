package app

import (
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// errNoUser is why per-PR state can't be kept: the App has no user, as when the local user couldn't be loaded.
var errNoUser = fmt.Errorf("db: state database is not available")

func (a *App) prStates() *model.Builder[models.PRState] {
	return model.Query[models.PRState]().WhereEq("user_id", a.user)
}

// savedLocalPath returns the local path saved for a PR, "" when none is.
func (a *App) savedLocalPath(owner, repo string, number int) (string, error) {
	if a.user == 0 {
		return "", errNoUser
	}
	s, err := a.prStates().WhereEq("owner", owner).WhereEq("repo", repo).WhereEq("number", number).First(a.ctx)
	if db.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.LocalPath, nil
}

// savedRepoPath returns the local path saved last for any PR of owner/repo, "" when none is.
func (a *App) savedRepoPath(owner, repo string) (string, error) {
	if a.user == 0 {
		return "", errNoUser
	}
	s, err := a.prStates().WhereEq("owner", owner).WhereEq("repo", repo).WhereNe("local_path", "").OrderByDesc("id").First(a.ctx)
	if db.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return s.LocalPath, nil
}

// saveLocalPath saves path as a PR's local path; "" clears it.
func (a *App) saveLocalPath(owner, repo string, number int, path string) error {
	if a.user == 0 {
		return errNoUser
	}
	_, err := model.Upsert(a.ctx, []models.PRState{{UserID: a.user, Owner: owner, Repo: repo, Number: number, LocalPath: path}},
		[]string{"user_id", "owner", "repo", "number"}, "local_path")
	return err
}
