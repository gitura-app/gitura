package app

import (
	"fmt"
	"slices"
	"strings"

	"app/internal/logger"
	"app/internal/model"
	"app/models"
)

// GetIgnoredCommenters returns the current list of ignored-commenter entries.
//
// Error prefix: "settings:" — load failure.
func (a *App) GetIgnoredCommenters() ([]model.IgnoredCommenterDTO, error) {
	p, err := a.preferences().load()
	if err != nil {
		return nil, err
	}
	return append([]model.IgnoredCommenterDTO{}, p.IgnoredCommenters...), nil
}

// AddIgnoredCommenter adds a GitHub login to the ignored-commenters list.
// Silently no-ops if the login is already present.
// Error prefixes: "validation:" — empty login; "settings:" — save failure.
func (a *App) AddIgnoredCommenter(login string) error {
	login = strings.TrimSpace(login)
	if login == "" {
		return fmt.Errorf("validation: login required")
	}
	err := a.preferences().update(func(p *models.Preferences) {
		if !slices.ContainsFunc(p.IgnoredCommenters, func(ic model.IgnoredCommenterDTO) bool { return ic.Login == login }) {
			p.IgnoredCommenters = append(p.IgnoredCommenters, model.IgnoredCommenterDTO{Login: login})
		}
	})
	if err != nil {
		return err
	}
	logger.L.Info("AddIgnoredCommenter", "login", login)
	return nil
}

// RemoveIgnoredCommenter removes a GitHub login from the ignored-commenters list.
// Silently no-ops if the login is not present.
// Error prefix: "settings:" — save failure.
func (a *App) RemoveIgnoredCommenter(login string) error {
	err := a.preferences().update(func(p *models.Preferences) {
		p.IgnoredCommenters = slices.DeleteFunc(p.IgnoredCommenters, func(ic model.IgnoredCommenterDTO) bool { return ic.Login == login })
	})
	if err != nil {
		return err
	}
	logger.L.Info("RemoveIgnoredCommenter", "login", login)
	return nil
}
