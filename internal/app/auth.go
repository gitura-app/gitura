package app

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/google/go-github/v93/github"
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
	a.deviceCode.Store(&info.DeviceCode)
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
	code := a.deviceCode.Load()
	if code == nil {
		logger.L.Warn("PollDeviceFlow called with no active device flow")
		return model.PollResult{Status: "error", Error: "no active device flow"}, fmt.Errorf("auth: no active device flow; call StartDeviceFlow first")
	}

	result, token, err := auth.PollForToken(*code, a.clientID)
	logger.L.Debug("poll result", "status", result.Status, "token_received", len(token) > 0, "err", err)

	if err != nil && result.Status != "expired" {
		logger.L.Error("PollForToken error", "err", err)
		return result, fmt.Errorf("auth: %w", err)
	}

	if result.Status == "complete" {
		tok := social.Token{Access: token}
		if err := a.finishDeviceFlow(tok); err != nil {
			return result, err
		}
		a.deviceCode.Store(nil)
		a.emit("auth:device-flow-complete")
		logger.L.Info("auth complete")
	}

	if result.Status == "expired" {
		logger.L.Warn("device flow expired")
		a.deviceCode.Store(nil)
		a.emit("auth:device-flow-expired")
	}

	return result, nil
}

func (a *App) finishDeviceFlow(tok social.Token) error {
	a.storedMu.Lock()
	defer a.storedMu.Unlock()
	saveErr := models.SaveGitHubToken(a.ctx, a.user, &tok)
	if saveErr != nil {
		logger.L.Warn("token save failed — token held in memory only", "err", saveErr)
	}
	_, err := a.adopt(tok)
	if err != nil && saveErr == nil {
		// The next restore then tries the stored token again, rather than going on as the previous account.
		a.clearToken()
	}
	return err
}

// GetAuthState returns the current authentication status, checking the user's stored token with GitHub.
//
// Error prefix: "auth:" — the stored token could not be read.
func (a *App) GetAuthState() (model.AuthState, error) {
	acc, err := a.restore()
	if err != nil || acc == nil {
		return model.AuthState{}, err
	}
	ghUser, _, err := acc.client.Users.Get(a.ctx, "")
	if err != nil {
		logger.L.Warn("GitHub token not confirmed", "err", err)
		var refused *github.ErrorResponse
		if errors.As(err, &refused) && refused.Response != nil && refused.Response.StatusCode == http.StatusUnauthorized {
			// Kept stored: the next call reads the row again, which another window may have signed in anew.
			a.account.CompareAndSwap(acc, nil)
		}
		return model.AuthState{}, nil
	}
	acc.login.Store(ghUser.Login)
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
	a.storedMu.Lock()
	err := models.SaveGitHubToken(a.ctx, a.user, nil)
	if err == nil {
		a.clearToken()
		// The next account must not see, or send, this one's unsent reviews.
		a.forgetReviews()
	}
	a.storedMu.Unlock()
	if err != nil {
		return fmt.Errorf("auth: delete the GitHub token: %w", err)
	}
	a.deviceCode.Store(nil)
	logger.L.Info("logged out")
	return nil
}
