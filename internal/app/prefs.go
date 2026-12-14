package app

import (
	"context"
	"fmt"

	"app/internal/logger"
	"app/internal/settings"
	"app/models"
)

// prefStore keeps the preferences every user has: settings.toml on the desktop, which the user may edit, and
// the user's row in the server build.
type prefStore interface {
	load() (models.Preferences, error)
	update(fn func(*models.Preferences)) error
}

// preferences returns the store of a's user's preferences.
func (a *App) preferences() prefStore {
	if a.prefs != nil {
		return a.prefs
	}
	return settingsPrefs{a}
}

// ignoredLogins returns the logins whose comments the user hides; none when the preferences can't be read.
func (a *App) ignoredLogins() map[string]struct{} {
	p, err := a.preferences().load()
	if err != nil {
		logger.L.Warn("ignored commenters unavailable", "err", err)
	}
	set := make(map[string]struct{}, len(p.IgnoredCommenters))
	for _, ic := range p.IgnoredCommenters {
		set[ic.Login] = struct{}{}
	}
	return set
}

// settingsPrefs keeps the preferences in settings.toml, through the App's cached copy.
type settingsPrefs struct{ a *App }

func (s settingsPrefs) load() (models.Preferences, error) {
	if err := s.a.loadConfig(); err != nil {
		return models.Preferences{}, fmt.Errorf("settings: load: %w", err)
	}
	return prefsOf(s.a.conf()), nil
}

func (s settingsPrefs) update(fn func(*models.Preferences)) error {
	_, err := s.a.updateConfig(func(cfg *settings.Config) error {
		p := prefsOf(cfg)
		fn(&p)
		cfg.IgnoredCommenters, cfg.IgnoredPRs, cfg.Keybindings, cfg.Appearance, cfg.Toggles = p.IgnoredCommenters, p.IgnoredPRs, p.Keybindings, p.Appearance, p.Toggles
		return nil
	})
	return err
}

func prefsOf(cfg *settings.Config) models.Preferences {
	return models.Preferences{
		IgnoredCommenters: cfg.IgnoredCommenters,
		IgnoredPRs:        cfg.IgnoredPRs,
		Keybindings:       cfg.Keybindings,
		Appearance:        cfg.Appearance,
		Toggles:           cfg.Toggles,
	}
}

// userPrefs keeps a server user's preferences in the user's row.
type userPrefs struct {
	ctx  context.Context
	user int64
}

func (u userPrefs) load() (models.Preferences, error) {
	p, err := models.UserPreferences(u.ctx, u.user)
	if err != nil {
		return p, fmt.Errorf("settings: load: %w", err)
	}
	return p, nil
}

func (u userPrefs) update(fn func(*models.Preferences)) error {
	if err := models.UpdatePreferences(u.ctx, u.user, fn); err != nil {
		return fmt.Errorf("settings: save: %w", err)
	}
	return nil
}
