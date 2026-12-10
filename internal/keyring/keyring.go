// Package keyring keeps the desktop's APP_KEY in the OS native keychain, and reads the GitHub token older
// versions kept there. It uses the service key "com.gitura.app" for all keyring operations.
package keyring

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

const (
	service = "com.gitura.app"
	// account held the GitHub token before it moved to the local user's encrypted column.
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

// System is the OS keychain.
var System Store = osKeyring{}

// AppKey returns the desktop's APP_KEY, storing generate's result on first use.
func AppKey(generate func() string) (string, error) {
	return AppKeyWith(System, generate)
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

// LegacyToken returns the GitHub token an older desktop version kept in k, or "" when there is none.
func LegacyToken(k Store) (string, error) {
	token, err := k.Get(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("keyring: read the GitHub token: %w", err)
	}
	return token, nil
}

// DeleteLegacyToken removes the token LegacyToken reads; a missing token is not an error.
func DeleteLegacyToken(k Store) error {
	err := k.Delete(service, account)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("keyring: delete the GitHub token: %w", err)
	}
	return nil
}

// serverSignInPrefix starts the account of each gitura server `gitura mcp --server` signed in to.
const serverSignInPrefix = "mcp-sign-in:"

// ServerSignIn returns what `gitura mcp --server` saved for the MCP endpoint at server, or "" when nothing is.
func ServerSignIn(k Store, server string) (string, error) {
	v, err := k.Get(service, serverSignInPrefix+server)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("keyring: read the sign-in to %s: %w", server, err)
	}
	return v, nil
}

// SaveServerSignIn saves v as the sign-in to the MCP endpoint at server; "" deletes it.
func SaveServerSignIn(k Store, server, v string) error {
	var err error
	if v == "" {
		if err = k.Delete(service, serverSignInPrefix+server); errors.Is(err, keyring.ErrNotFound) {
			err = nil
		}
	} else {
		err = k.Set(service, serverSignInPrefix+server, v)
	}
	if err != nil {
		return fmt.Errorf("keyring: save the sign-in to %s: %w", server, err)
	}
	return nil
}
