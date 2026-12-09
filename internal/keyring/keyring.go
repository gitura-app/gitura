// Package keyring provides token persistence via the OS native keychain.
// It uses the service key "com.gitura.app" for all keyring operations.
package keyring

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"

	"app/internal/logger"
)

const (
	service = "com.gitura.app"
	account = "github-token"
	// appKeyAccount holds the desktop's APP_KEY, which decrypts the tokens in its database.
	appKeyAccount = "app-key"
)

// Store is the interface used for OS keychain operations.
// It is satisfied by the real keyring and by test doubles.
type Store interface {
	Set(service, account, password string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

// osKeyring adapts the package-level functions from go-keyring to the
// Store interface so that production code can be swapped for test doubles.
type osKeyring struct{}

// Set stores pwd in the OS keychain under svc and acct.
func (osKeyring) Set(svc, acct, pwd string) error {
	return keyring.Set(svc, acct, pwd)
}

// Get retrieves the password stored in the OS keychain for svc and acct.
func (osKeyring) Get(svc, acct string) (string, error) {
	return keyring.Get(svc, acct)
}

// Delete removes the password stored in the OS keychain for svc and acct.
func (osKeyring) Delete(svc, acct string) error {
	return keyring.Delete(svc, acct)
}

// defaultKeyring is the production keyring used when no override is supplied.
var defaultKeyring Store = osKeyring{}

// SaveToken persists the GitHub access token to the OS keychain.
func SaveToken(token string) error {
	return SaveTokenWith(defaultKeyring, token)
}

// LoadToken retrieves the stored GitHub access token from the OS keychain.
// Returns an error if no token is stored.
func LoadToken() (string, error) {
	return LoadTokenWith(defaultKeyring)
}

// DeleteToken removes the stored GitHub access token from the OS keychain.
// Returns an error only if the delete fails; a missing token is not an error.
func DeleteToken() error {
	return DeleteTokenWith(defaultKeyring)
}

// AppKey returns the desktop's APP_KEY, storing generate's result on first use.
func AppKey(generate func() string) (string, error) {
	return AppKeyWith(defaultKeyring, generate)
}

// AppKeyWith is AppKey with the supplied Store.
func AppKeyWith(k Store, generate func() string) (string, error) {
	key, err := k.Get(service, appKeyAccount)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, keyring.ErrNotFound) {
		return "", fmt.Errorf("keyring: read the app key: %w", err)
	}
	key = generate()
	if err := k.Set(service, appKeyAccount, key); err != nil {
		return "", fmt.Errorf("keyring: save the app key: %w", err)
	}
	return key, nil
}

// SaveTokenWith persists the token using the supplied Store.
func SaveTokenWith(k Store, token string) error {
	logger.L.Debug("keyring: saving token")
	err := k.Set(service, account, token)
	if err != nil {
		logger.L.Error("keyring: save failed", "err", err)
	} else {
		logger.L.Debug("keyring: token saved")
	}
	return err
}

// LoadTokenWith retrieves the token using the supplied Store.
func LoadTokenWith(k Store) (string, error) {
	logger.L.Debug("keyring: loading token")
	token, err := k.Get(service, account)
	if err != nil {
		logger.L.Debug("keyring: load failed", "err", err)
	} else {
		logger.L.Debug("keyring: token loaded", "empty", token == "")
	}
	return token, err
}

// DeleteTokenWith removes the token using the supplied Store.
// A missing token is treated as a no-op (not an error).
func DeleteTokenWith(k Store) error {
	logger.L.Debug("keyring: deleting token")
	err := k.Delete(service, account)
	if err == keyring.ErrNotFound {
		logger.L.Debug("keyring: token not found (no-op)")
		return nil
	}
	if err != nil {
		logger.L.Error("keyring: delete failed", "err", err)
	} else {
		logger.L.Debug("keyring: token deleted")
	}
	return err
}
