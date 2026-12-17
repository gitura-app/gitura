package review

import (
	"fmt"

	"go.laravel.com/model"

	"app/models"
)

// errNoUser is why viewed marks can't be kept: the session has no user, as when the local user couldn't be loaded.
var errNoUser = fmt.Errorf("db: state database is not available")

func (s *Session) viewedSubmoduleFiles() *model.Builder[models.ViewedSubmoduleFile] {
	return model.Query[models.ViewedSubmoduleFile]().WhereEq("user_id", s.user).
		WhereEq("owner", s.prOwner).WhereEq("repo", s.prRepo).WhereEq("number", s.prNumber)
}

// listSubViewed returns the loaded PR's viewed marks kept in the app.
func (s *Session) listSubViewed() ([]models.ViewedSubmoduleFile, error) {
	if s.user == 0 {
		return nil, errNoUser
	}
	return s.viewedSubmoduleFiles().Get(s.ctx)
}

// saveSubViewed keeps a viewed mark on id, a file of the loaded PR, made on change fp.
func (s *Session) saveSubViewed(id fileID, fp string) error {
	if s.user == 0 {
		return errNoUser
	}
	_, err := model.Upsert(s.ctx, []models.ViewedSubmoduleFile{{
		UserID: s.user, Owner: s.prOwner, Repo: s.prRepo, Number: s.prNumber,
		Submodule: id.repo, Path: id.path, Pointer: id.pointer, Fingerprint: fp,
	}}, []string{"user_id", "owner", "repo", "number", "submodule", "path", "pointer"}, "fingerprint")
	return err
}

func (s *Session) deleteSubViewed(id fileID) error {
	if s.user == 0 {
		return errNoUser
	}
	_, err := s.viewedSubmoduleFiles().WhereEq("submodule", id.repo).WhereEq("path", id.path).WhereEq("pointer", id.pointer).Delete(s.ctx)
	return err
}
