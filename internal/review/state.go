package review

import (
	"fmt"

	"go.laravel.com/model"

	"app/models"
)

// errNoUser is why viewed marks can't be kept: the session has no user, as when the local user couldn't be loaded.
var errNoUser = fmt.Errorf("db: state database is not available")

func (a *Session) viewedSubmoduleFiles() *model.Builder[models.ViewedSubmoduleFile] {
	return model.Query[models.ViewedSubmoduleFile]().WhereEq("user_id", a.user).
		WhereEq("owner", a.prOwner).WhereEq("repo", a.prRepo).WhereEq("number", a.prNumber)
}

// listSubViewed returns the loaded PR's viewed marks kept in the app.
func (a *Session) listSubViewed() ([]models.ViewedSubmoduleFile, error) {
	if a.user == 0 {
		return nil, errNoUser
	}
	return a.viewedSubmoduleFiles().Get(a.ctx)
}

// saveSubViewed keeps a viewed mark on id, a file of the loaded PR, made on change fp.
func (a *Session) saveSubViewed(id fileID, fp string) error {
	if a.user == 0 {
		return errNoUser
	}
	_, err := model.Upsert(a.ctx, []models.ViewedSubmoduleFile{{
		UserID: a.user, Owner: a.prOwner, Repo: a.prRepo, Number: a.prNumber,
		Submodule: id.repo, Path: id.path, Pointer: id.pointer, Fingerprint: fp,
	}}, []string{"user_id", "owner", "repo", "number", "submodule", "path", "pointer"}, "fingerprint")
	return err
}

func (a *Session) deleteSubViewed(id fileID) error {
	if a.user == 0 {
		return errNoUser
	}
	_, err := a.viewedSubmoduleFiles().WhereEq("submodule", id.repo).WhereEq("path", id.path).WhereEq("pointer", id.pointer).Delete(a.ctx)
	return err
}
