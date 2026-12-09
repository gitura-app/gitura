package remote

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInline_HTMLPath_SendsTheFileAsHTML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "visual.html")
	require.NoError(t, os.WriteFile(path, []byte("<p>hi & bye</p>"), 0o600))

	out, err := Inline("set_visual", json.RawMessage(`{"grill_id":"g","html_path":"`+path+`","note":"n"}`))
	require.NoError(t, err)
	var got map[string]string
	require.NoError(t, json.Unmarshal(out, &got))
	assert.Equal(t, map[string]string{"grill_id": "g", "html": "<p>hi & bye</p>", "note": "n"}, got)
}

func TestInline_TourPath_SendsTheFileAsTourJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tour.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1}`), 0o600))

	out, err := Inline("start_review", json.RawMessage(`{"tour_path":"`+path+`"}`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"tour_json":"{\"version\":1}"}`, string(out))
}

func TestInline_OtherToolOrNoPath_ArgumentsUnchanged(t *testing.T) {
	for _, tc := range []struct{ tool, args string }{
		{"post_inbox_item", `{"title":"t","html_path":"/x"}`},
		{"set_visual", `{"grill_id":"g","html":"<p>"}`},
		{"set_visual", ``},
	} {
		out, err := Inline(tc.tool, json.RawMessage(tc.args))
		require.NoError(t, err)
		assert.Equal(t, tc.args, string(out))
	}
}

func TestInline_BadPath_ValidationOrNotFound(t *testing.T) {
	_, err := Inline("set_visual", json.RawMessage(`{"html_path":"relative.html"}`))
	assert.ErrorContains(t, err, "validation: html_path")
	_, err = Inline("set_visual", json.RawMessage(`{"html_path":"`+filepath.Join(t.TempDir(), "missing.html")+`"}`))
	assert.ErrorContains(t, err, "notfound:")
	_, err = Inline("set_visual", json.RawMessage(`{"html":"<p>","html_path":"/x.html"}`))
	assert.ErrorContains(t, err, "not both")
}

func TestEndpoint_BaseURL_AddsMCPPath(t *testing.T) {
	got, err := Endpoint("https://gitura.example.com")
	require.NoError(t, err)
	assert.Equal(t, "https://gitura.example.com/mcp", got)
	got, err = Endpoint("https://gitura.example.com/custom/mcp")
	require.NoError(t, err)
	assert.Equal(t, "https://gitura.example.com/custom/mcp", got)
	_, err = Endpoint("gitura.example.com")
	assert.Error(t, err)
}
