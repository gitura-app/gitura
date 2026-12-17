package review

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFileAtHead_SameFileTwice_FetchesOnce(t *testing.T) {
	var fetched atomic.Int32
	app := subApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/contents/a.go" && r.URL.Query().Get("ref") == "sha":
			if fetched.Add(1) == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`{"type":"file","encoding":"base64","content":"aGk="}`))
		case r.URL.Path == "/repos/o/r/pulls/1/files":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})

	_, err := app.GetFileAtHead("", "a.go")
	require.Error(t, err, "first fetch fails")
	for range 2 {
		content, err := app.GetFileAtHead("", "a.go")
		require.NoError(t, err)
		assert.Equal(t, "hi", content)
	}
	assert.Equal(t, int32(2), fetched.Load(), "a failure is not cached, a success is")
}
