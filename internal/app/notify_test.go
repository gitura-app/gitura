package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
	"app/internal/remote"
	"app/internal/settings"
	"app/models"
)

// fixedPrefs is a prefStore holding the toggles it was given.
type fixedPrefs map[string]bool

func (f fixedPrefs) load() (models.Preferences, error) {
	return models.Preferences{Toggles: f}, nil
}

func (fixedPrefs) update(func(*models.Preferences)) error { return nil }

// pushed returns an App whose web push records the notices it sends.
func pushed(toggles map[string]bool) (*App, *[]model.Notice) {
	a := New("")
	a.prefs = fixedPrefs(toggles)
	var sent []model.Notice
	a.Push = func(n model.Notice) { sent = append(sent, n) }
	return a, &sent
}

func TestAgentNotice_DesktopWindowNotServingAgents_StaysQuiet(t *testing.T) {
	a, sent := pushed(nil)
	a.agentNotice(model.Notice{Kind: model.NoticeInbox, Title: "x"})
	assert.Empty(t, *sent)

	a.serveMCP = true
	a.agentNotice(model.Notice{Kind: model.NoticeInbox, Title: "x"})
	assert.Len(t, *sent, 1)
}

func TestAgentNotice_ServerBuild_StreamsEveryNoticePushesOnlyKindsOn(t *testing.T) {
	a, sent := pushed(map[string]bool{"notify_grill": false, "notify_review": true})
	var streamed []string
	a.Emit = func(name string, data any) { streamed = append(streamed, name+":"+data.(model.Notice).Kind) }

	for _, kind := range []string{model.NoticeGrill, model.NoticeReview, model.NoticeInbox} {
		a.agentNotice(model.Notice{Kind: kind, Title: "x"})
	}

	assert.Equal(t, []string{"notice:grill", "notice:review", "notice:inbox"}, streamed)
	kinds := []string{}
	for _, n := range *sent {
		kinds = append(kinds, n.Kind)
	}
	assert.Equal(t, []string{model.NoticeReview, model.NoticeInbox}, kinds)
}

func TestRunNotice_Results_FailedNamesExitCodeStoppedSkipped(t *testing.T) {
	a, sent := pushed(nil)
	a.runNotice(model.RunResult{CommandName: "lint", Cancelled: true, ExitCode: -1})
	a.runNotice(model.RunResult{CommandName: "lint", ExitCode: 2})
	a.runNotice(model.RunResult{CommandName: "test"})

	assert.Equal(t, []model.Notice{
		{Kind: model.NoticeRun, Title: "lint failed", Body: "Exit code 2."},
		{Kind: model.NoticeRun, Title: "test finished"},
	}, *sent)
}

func TestRelay_ServerNotice_ShownByWindowServingAgents(t *testing.T) {
	a, sent := pushed(nil)
	e := remote.Event{Name: "notice", Data: []byte(`{"kind":"inbox","title":"Deploy?","id":"i1"}`)}
	a.relay(e)
	assert.Empty(t, *sent)

	a.serveMCP = true
	a.relay(e)
	assert.Equal(t, []model.Notice{{Kind: model.NoticeInbox, Title: "Deploy?", ID: "i1"}}, *sent)
}

func TestNotify_DaemonBehind_QueuesThenDrops(t *testing.T) {
	a := New("")
	a.prefs = fixedPrefs(nil)
	a.notices = make(chan model.Notice, 1)

	a.notify(model.Notice{Kind: model.NoticeInbox, Title: "first"})
	a.notify(model.Notice{Kind: model.NoticeInbox, Title: "second"})

	assert.Len(t, a.notices, 1)
	assert.Equal(t, "first", (<-a.notices).Title)
}

// brokenPrefs is a prefStore that can't be read.
type brokenPrefs struct{}

func (brokenPrefs) load() (models.Preferences, error) {
	return models.Preferences{}, errors.New("settings: parse settings.toml: bad")
}

func (brokenPrefs) update(func(*models.Preferences)) error { return nil }

func TestNotify_SettingsUnreadable_SendsNothing(t *testing.T) {
	a, sent := pushed(nil)
	a.prefs = brokenPrefs{}

	a.notify(model.Notice{Kind: model.NoticeInbox, Title: "x"})

	assert.Empty(t, *sent)
}

func TestNoticeOn_SettingsFileUnreadableAtStartup_StaysOffUntilSaved(t *testing.T) {
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	require.NoError(t, os.MkdirAll(filepath.Join(cfgHome, "gitura"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(cfgHome, "gitura", "settings.toml"), []byte("toggles = ["), 0o600))
	a := New("")

	require.Error(t, a.loadConfig())
	assert.False(t, a.noticeOn(model.NoticeInbox))

	a.applyConfig(settings.Config{})
	assert.True(t, a.noticeOn(model.NoticeInbox))
}
