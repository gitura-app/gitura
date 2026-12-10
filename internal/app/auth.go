package app

import (
	"fmt"

	"go.laravel.com/auth/social"

	"app/internal/auth"
	"app/internal/logger"
	"app/internal/model"
	"app/models"
)

// StartDeviceFlow initiates GitHub OAuth device flow.
// Stores device_code in memory; returns display data to the frontend.
func (a *App) StartDeviceFlow() (model.DeviceFlowInfo, error) {
	logger.L.Info("StartDeviceFlow called")
	info, err := auth.StartDeviceFlow(a.clientID)
	if err != nil {
		logger.L.Error("StartDeviceFlow failed", "err", err)
		return model.DeviceFlowInfo{}, fmt.Errorf("auth: %w", err)
	}
	a.deviceCode = info.DeviceCode
	logger.L.Info("device flow started",
		"user_code", info.UserCode,
		"verification_uri", info.VerificationURI,
		"expires_in", info.ExpiresIn,
		"interval", info.Interval,
	)
	return info, nil
}

// PollDeviceFlow polls GitHub for token completion.
// On success, saves the token to the local user's row, initialises the GitHub client,
// and emits the "auth:device-flow-complete" event to the frontend.
func (a *App) PollDeviceFlow() (model.PollResult, error) {
	if a.deviceCode == "" {
		logger.L.Warn("PollDeviceFlow called with no active device flow")
		return model.PollResult{Status: "error", Error: "no active device flow"}, fmt.Errorf("auth: no active device flow; call StartDeviceFlow first")
	}

	result, token, err := auth.PollForToken(a.deviceCode, a.clientID)
	logger.L.Debug("poll result", "status", result.Status, "token_received", len(token) > 0, "err", err)

	if err != nil && result.Status != "expired" {
		logger.L.Error("PollForToken error", "err", err)
		return result, fmt.Errorf("auth: %w", err)
	}

	if result.Status == "complete" {
		tok := social.Token{Access: token}
		if err := models.SaveGitHubToken(a.ctx, a.user, &tok); err != nil {
			logger.L.Warn("token save failed — token held in memory only", "err", err)
		}
		if err := a.useToken(tok); err != nil {
			return result, err
		}
		a.deviceCode = ""
		a.emit("auth:device-flow-complete")
		logger.L.Info("auth complete")
	}

	if result.Status == "expired" {
		logger.L.Warn("device flow expired")
		a.deviceCode = ""
		a.emit("auth:device-flow-expired")
	}

	return result, nil
}

// GetAuthState returns the current authentication status, checking the user's stored token with GitHub.
//
// Error prefix: "auth:" — the stored token could not be read.
func (a *App) GetAuthState() (model.AuthState, error) {
	if a.ghClient == nil {
		tok, err := models.GitHubToken(a.ctx, a.user)
		if err != nil {
			return model.AuthState{}, fmt.Errorf("auth: read the GitHub token: %w", err)
		}
		if tok == nil {
			return model.AuthState{}, nil
		}
		if err := a.useToken(*tok); err != nil {
			return model.AuthState{}, err
		}
	}
	ghUser, _, err := a.ghClient.Users.Get(a.ctx, "")
	if err != nil {
		// Kept stored: GitHub may only be unreachable, so the next call tries the token again.
		logger.L.Warn("GitHub token rejected", "err", err)
		a.clearToken()
		return model.AuthState{}, nil
	}
	a.login = ghUser.GetLogin()
	return model.AuthState{
		IsAuthenticated: true,
		Login:           ghUser.GetLogin(),
		AvatarURL:       ghUser.GetAvatarURL(),
	}, nil
}

// Logout deletes the user's stored GitHub token and clears in-memory auth state.
//
// Error prefix: "auth:" — the token could not be deleted.
func (a *App) Logout() error {
	if err := models.SaveGitHubToken(a.ctx, a.user, nil); err != nil {
		return fmt.Errorf("auth: delete the GitHub token: %w", err)
	}
	a.clearToken()
	a.deviceCode = ""
	logger.L.Info("logged out")
	return nil
}
