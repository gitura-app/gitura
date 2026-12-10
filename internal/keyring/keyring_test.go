package keyring_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gokeyring "github.com/zalando/go-keyring"

	"app/internal/keyring"
)

// fakeKeyring is an in-memory Store for testing.
type fakeKeyring struct {
	data map[string]string
	err  error // if set, every operation returns this error
}

func newFakeKeyring() *fakeKeyring {
	return &fakeKeyring{data: make(map[string]string)}
}

func (f *fakeKeyring) Set(svc, acct, pwd string) error {
	if f.err != nil {
		return f.err
	}
	f.data[svc+":"+acct] = pwd
	return nil
}

func (f *fakeKeyring) Get(svc, acct string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	val, ok := f.data[svc+":"+acct]
	if !ok {
		return "", gokeyring.ErrNotFound
	}
	return val, nil
}

func (f *fakeKeyring) Delete(svc, acct string) error {
	if f.err != nil {
		return f.err
	}
	key := svc + ":" + acct
	if _, ok := f.data[key]; !ok {
		return gokeyring.ErrNotFound
	}
	delete(f.data, key)
	return nil
}

func TestLegacyToken_Saved_ReturnsIt(t *testing.T) {
	k := newFakeKeyring()
	k.data["com.gitura.app:github-token"] = "tok123"
	val, err := keyring.LegacyToken(k)
	require.NoError(t, err)
	assert.Equal(t, "tok123", val)
}

func TestLegacyToken_NoEntry_ReturnsEmpty(t *testing.T) {
	val, err := keyring.LegacyToken(newFakeKeyring())
	require.NoError(t, err)
	assert.Empty(t, val)
}

func TestLegacyToken_StoreFails_ReturnsError(t *testing.T) {
	_, err := keyring.LegacyToken(&fakeKeyring{data: map[string]string{}, err: errors.New("locked")})
	require.Error(t, err)
}

func TestDeleteLegacyToken_NotFound_NoError(t *testing.T) {
	require.NoError(t, keyring.DeleteLegacyToken(newFakeKeyring()))
}

func TestDeleteLegacyToken_StoreFails_ReturnsError(t *testing.T) {
	k := newFakeKeyring()
	k.data["com.gitura.app:github-token"] = "tok"
	k.err = errors.New("permission denied")
	require.Error(t, keyring.DeleteLegacyToken(k))
}

func TestAppKeyWith_FirstThenSecondCall_GeneratesOnce(t *testing.T) {
	k := newFakeKeyring()
	calls := 0
	generate := func() string { calls++; return "base64:key" }

	first, err := keyring.AppKeyWith(k, generate)
	require.NoError(t, err)
	second, err := keyring.AppKeyWith(k, generate)
	require.NoError(t, err)

	assert.Equal(t, "base64:key", first)
	assert.Equal(t, first, second)
	assert.Equal(t, 1, calls)
}
