package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"app/models"
)

// ignoredPRPattern matches "owner/repo" or "owner/repo#12", within GitHub's characters and lengths for owner and
// repository names.
var ignoredPRPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}(#[1-9][0-9]{0,9})?$`)

// maxIgnoredPRs caps the list, since anyone who signs up to a server can add to theirs.
const maxIgnoredPRs = 1000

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

// IgnorePR hides a repository ("owner/repo") or pull request ("owner/repo#12") from the PR list and returns the
// saved list. An entry already there, in any case, is kept once.
//
// Error prefixes: "validation:" — entry is neither form, or the list is full; "settings:" — save failure.
func (a *App) IgnorePR(entry string) ([]string, error) {
	if !ignoredPRPattern.MatchString(entry) {
		return nil, fmt.Errorf("validation: %q is not owner/repo or owner/repo#number", entry)
	}
	full := false
	list, err := a.editIgnoredPRs(func(list []string) []string {
		if slices.ContainsFunc(list, func(e string) bool { return strings.EqualFold(e, entry) }) {
			return list
		}
		if full = len(list) >= maxIgnoredPRs; full {
			return list
		}
		return append(list, entry)
	})
	if err == nil && full {
		return nil, fmt.Errorf("validation: you can ignore up to %d repositories and pull requests; show some again first", maxIgnoredPRs)
	}
	return list, err
}

// UnignorePR shows a repository or pull request in the PR list again and returns the saved list.
//
// Error prefix: "settings:" — save failure.
func (a *App) UnignorePR(entry string) ([]string, error) {
	return a.editIgnoredPRs(func(list []string) []string {
		return slices.DeleteFunc(list, func(e string) bool { return strings.EqualFold(e, entry) })
	})
}

func (a *App) editIgnoredPRs(fn func([]string) []string) ([]string, error) {
	var saved []string
	err := a.preferences().update(func(p *models.Preferences) {
		p.IgnoredPRs = fn(p.IgnoredPRs)
		saved = append([]string{}, p.IgnoredPRs...)
	})
	return saved, err
}
