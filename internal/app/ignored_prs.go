package app

import (
	"fmt"
	"regexp"

	"app/models"
)

// ignoredPRPattern matches "owner/repo" or "owner/repo#12", with GitHub's characters for owner and repository names.
var ignoredPRPattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+(#[1-9][0-9]*)?$`)

// GetIgnoredPRs returns the repositories ("owner/repo") and pull requests ("owner/repo#12") the PR list hides.
//
// Error prefix: "settings:" — load failure.
func (a *App) GetIgnoredPRs() ([]string, error) {
	p, err := a.preferences().load()
	if err != nil {
		return nil, err
	}
	return append([]string{}, p.IgnoredPRs...), nil
}

// SetIgnoredPRs replaces the repositories and pull requests the PR list hides.
//
// Error prefixes: "validation:" — an entry is neither "owner/repo" nor "owner/repo#12"; "settings:" — save failure.
func (a *App) SetIgnoredPRs(entries []string) error {
	for _, e := range entries {
		if !ignoredPRPattern.MatchString(e) {
			return fmt.Errorf("validation: %q is not owner/repo or owner/repo#number", e)
		}
	}
	return a.preferences().update(func(p *models.Preferences) { p.IgnoredPRs = entries })
}
