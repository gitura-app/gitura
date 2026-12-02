package guide

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitura/internal/model"
)

func TestParsePRRef_Forms_ParsesOwnerRepoNumber(t *testing.T) {
	for _, ref := range []string{"acme/api#12", " acme/api#12 ", "https://github.com/acme/api/pull/12", "https://github.com/acme/api/pull/12/files", "my-org.x/api_v2.go#12"} {
		_, _, n, err := ParsePRRef(ref)
		require.NoError(t, err, ref)
		assert.Equal(t, 12, n, ref)
	}
}

func TestParsePRRef_URL_ReturnsOwnerRepo(t *testing.T) {
	owner, repo, _, err := ParsePRRef("https://github.com/acme/api/pull/12")
	require.NoError(t, err)
	assert.Equal(t, []string{"acme", "api"}, []string{owner, repo})
}

func TestParsePRRef_Malformed_ReturnsValidationError(t *testing.T) {
	for _, ref := range []string{"", "acme/api", "acme#1", "acme/api#0", "acme/api#x", "a/b/c#1", "https://gitlab.com/a/b/pull/1", "../api#1", "acme/..#1", "ac?me/api#1", "acme/a%2fpi#1", "https://github.com/a?x/b/pull/1"} {
		_, _, _, err := ParsePRRef(ref)
		require.Error(t, err, ref)
		assert.True(t, strings.HasPrefix(err.Error(), "validation:"), ref)
	}
}

func TestParseTour_ValidFile_FillsDefaults(t *testing.T) {
	tour, err := ParseTour([]byte(`{
		"version": 1, "title": " Stack ",
		"stops": [
			{"id": "a", "title": "API", "pr": "https://github.com/acme/api/pull/7", "focus": [{"path": "x.go", "start_line": 3}]},
			{"id": "b", "title": "Local", "local": {"repo": "acme/web"}}
		]}`))
	require.NoError(t, err)
	assert.Equal(t, "Stack", tour.Title)
	assert.Equal(t, "acme/api#7", tour.Stops[0].PR)
	assert.Equal(t, model.GuideFocus{Path: "x.go", Side: "RIGHT", StartLine: 3, EndLine: 3}, tour.Stops[0].Focus[0])
	assert.Equal(t, "merge-base", tour.Stops[1].Local.Base)
}

func TestParseTour_Invalid_ReturnsError(t *testing.T) {
	cases := map[string]string{
		"version":       `{"version": 2, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1"}]}`,
		"unknown field": `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1", "prr": 1}]}`,
		"no stops":      `{"version": 1, "title": "t", "stops": []}`,
		"duplicate id":  `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1"}, {"id": "a", "title": "b", "pr": "a/b#2"}]}`,
		"both targets":  `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1", "local": {"path": "/x"}}]}`,
		"no target":     `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a"}]}`,
		"bad id":        `{"version": 1, "title": "t", "stops": [{"id": "a b", "title": "a", "pr": "a/b#1"}]}`,
		"bad range":     `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1", "focus": [{"path": "f", "start_line": 5, "end_line": 2}]}]}`,
		"bad verdict":   `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1", "verdict": "lgtm"}]}`,
		"bad risk":      `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1", "risk": "huge"}]}`,
		"trailing":      `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1"}]} {}`,
		"message stop":  `{"version": 1, "title": "t", "stops": [{"id": "a", "title": "a", "pr": "a/b#1"}], "messages": [{"stop_id": "zz", "author": "user", "body": "x"}]}`,
	}
	for name, body := range cases {
		_, err := ParseTour([]byte(body))
		assert.Error(t, err, name)
	}
}

func TestParseTour_TooLarge_ReturnsError(t *testing.T) {
	_, err := ParseTour(make([]byte, MaxTourBytes+1))
	assert.ErrorContains(t, err, "larger than")
}

func TestMarshalTour_RoundTrip_ParsesBack(t *testing.T) {
	in := model.GuideTour{Title: "t", Stops: []model.GuideStop{{ID: "a", Title: "a", PR: "a/b#1", Verdict: "approve"}}}
	b, err := MarshalTour(in)
	require.NoError(t, err)
	out, err := ParseTour(b)
	require.NoError(t, err)
	assert.Equal(t, "approve", out.Stops[0].Verdict)
	assert.Equal(t, TourVersion, out.Version)
}

func TestMarshalTour_TooLarge_ReturnsError(t *testing.T) {
	in := model.GuideTour{Title: "t", IntroMD: strings.Repeat("x", MaxTourBytes)}
	_, err := MarshalTour(in)
	assert.ErrorContains(t, err, "larger than")
}
