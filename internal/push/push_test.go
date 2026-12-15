package push

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublic_Addresses_RefusesInternalOnes(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1":            false,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.1":          false,
		"169.254.169.254":      false,
		"100.64.0.1":           false,
		"0.0.0.0":              false,
		"0.1.2.3":              false,
		"224.0.0.1":            false,
		"::1":                  false,
		"::":                   false,
		"fe80::1":              false,
		"fd00::1":              false,
		"ff02::1":              false,
		"::ffff:127.0.0.1":     false,
		"::ffff:10.0.0.1":      false,
		"192.0.0.8":            false,
		"192.0.2.1":            false,
		"198.18.0.1":           false,
		"198.19.255.254":       false,
		"198.51.100.7":         false,
		"203.0.113.9":          false,
		"240.0.0.1":            false,
		"255.255.255.255":      false,
		"64:ff9b::a00:1":       false,
		"2001:db8::1":          false,
		"2002:a00:1::1":        false,
		"2001::1":              false,
		"100::1":               false,
		"100:0:0:1::1":         false,
		"8.8.8.8":              true,
		"142.250.80.10":        true,
		"2001:4860:4860::8888": true,
	} {
		t.Run(addr, func(t *testing.T) {
			assert.Equal(t, want, public(netip.MustParseAddr(addr)))
		})
	}
}

// counted returns a server that counts the requests it gets.
func counted(t *testing.T, h http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestGuarded_LoopbackEndpoint_IsNotDialed(t *testing.T) {
	srv, hits := counted(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })

	res, err := guarded.Post(srv.URL, "application/octet-stream", nil)
	if res != nil {
		require.NoError(t, res.Body.Close())
	}

	require.ErrorContains(t, err, "non-public address 127.0.0.1")
	assert.Zero(t, hits.Load())
}

func TestGuarded_Redirect_IsNotFollowed(t *testing.T) {
	sentinel, hits := counted(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
	redirector, _ := counted(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, sentinel.URL, http.StatusFound)
	})
	// The dial guard would refuse httptest's loopback address; this exercises the redirect policy alone.
	client := *guarded
	client.Transport = http.DefaultTransport

	res, err := client.Post(redirector.URL, "application/octet-stream", nil)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	assert.Equal(t, http.StatusFound, res.StatusCode)
	assert.Zero(t, hits.Load())
}
