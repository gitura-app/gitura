package remote

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBrowserLink_NonHTTPLinks_Refused(t *testing.T) {
	for _, link := range []string{"file:///etc/passwd", "javascript:alert(1)", "smb://host/share", "-a Calculator", "/oauth/authorize", "https://"} {
		assert.Error(t, browserLink(link), link)
	}
	for _, link := range []string{"https://gitura.example.com/oauth/authorize?state=x", "http://127.0.0.1:8000/oauth/authorize"} {
		assert.NoError(t, browserLink(link), link)
	}
}
