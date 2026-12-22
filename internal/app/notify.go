package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"app/internal/logger"
	"app/internal/model"
)

// noticeData keys in a desktop notification's data, read back when it is clicked.
const (
	noticeKindKey = "kind"
	noticeIDKey   = "id"
)

// noticeQueue is how many desktop notifications may wait for the notification daemon before new ones are dropped.
const noticeQueue = 16

// configureNotices adds the desktop notification service to opts, starting before a, which may notify as soon
// as it starts.
func configureNotices(opts *application.Options, a *App) {
	a.notifier = notifications.New()
	a.notifier.OnNotificationResponse(a.noticeClicked)
	opts.Services = append([]application.Service{application.NewService(a.notifier)}, opts.Services...)
	a.notices = make(chan model.Notice, noticeQueue)
	go a.showNotices()
}

// agentNotice is the stores' OnNotice. On the desktop only the window serving agents notifies, so other
// windows following the same database stay quiet; the server build also passes every notice to the user's
// event streams, where desktops following the server show it under their own settings.
func (a *App) agentNotice(n model.Notice) {
	if a.Emit != nil {
		a.Emit("notice", n)
	} else if !a.serveMCP {
		return
	}
	a.notify(n)
}

// notify tells the user about n, unless they turned its kind off: as web push in the server build, else as a
// desktop notification while the window isn't focused.
func (a *App) notify(n model.Notice) {
	if !a.noticeOn(n.Kind) {
		return
	}
	if a.Push != nil {
		a.Push(n)
		return
	}
	if a.notices == nil {
		return
	}
	select {
	case a.notices <- n:
	default:
		logger.L.Warn("notification dropped: the notification daemon is not keeping up", "kind", n.Kind)
	}
}

// showNotices shows queued notices one at a time, so a notification daemon that stops answering (D-Bus calls
// have no deadline) holds up only this loop, never the write that raised the notice.
func (a *App) showNotices() {
	asked := false
	for n := range a.notices {
		if w, ok := mainWindow(); ok && w.IsFocused() {
			continue
		}
		if !asked {
			// macOS asks the user the first time, and can wait minutes for an answer; the other platforms always allow.
			if _, err := a.notifier.RequestNotificationAuthorization(); err != nil {
				logger.L.Warn("notifications not authorized", "err", err)
			}
			asked = true
		}
		// The user may have turned the kind off while the notice waited.
		if !a.noticeOn(n.Kind) {
			continue
		}
		err := a.notifier.SendNotification(notifications.NotificationOptions{
			ID: uuid.NewString(), Title: n.Title, Body: n.Body,
			Data: map[string]any{noticeKindKey: n.Kind, noticeIDKey: n.ID},
		})
		if err != nil {
			logger.L.Warn("notification failed", "kind", n.Kind, "err", err)
		}
	}
}

// noticeOn reports whether the user keeps notifications of kind on; they are on until turned off, and off while
// the settings can't be read, as the user may have turned them off.
func (a *App) noticeOn(kind string) bool {
	p, err := a.preferences().load()
	if err == nil && a.prefs == nil && a.cfgFallback.Load() {
		err = errors.New("settings: settings.toml couldn't be read at startup")
	}
	if err != nil {
		logger.L.Warn("notification settings unavailable; not notifying", "err", err)
		return false
	}
	on, set := p.Toggles["notify_"+kind]
	return on || !set
}

// noticeClicked brings the window forward and opens what the clicked notification is about.
func (a *App) noticeClicked(r notifications.NotificationResult) {
	if r.Error != nil || r.Response.ActionIdentifier != notifications.DefaultActionIdentifier {
		return
	}
	kind, _ := r.Response.UserInfo[noticeKindKey].(string)
	id, _ := r.Response.UserInfo[noticeIDKey].(string)
	raiseWindow()
	var t launchTarget
	switch kind {
	case model.NoticeInbox:
		t.inbox = true
	case model.NoticeReview:
		t.guideID = id
	case model.NoticeGrill:
		t.grillID = id
	case model.NoticeProposal:
		t.repo, t.ref, _ = strings.Cut(id, "#")
		t.proposals = true
	default:
		return
	}
	a.launch.Store(&t)
	a.emit("launch")
}

// runNotice tells the user a command run ended, unless they stopped it.
func (a *App) runNotice(r model.RunResult) {
	if r.Cancelled {
		return
	}
	title, body := r.CommandName+" finished", ""
	if r.ExitCode != 0 {
		title, body = r.CommandName+" failed", fmt.Sprintf("Exit code %d.", r.ExitCode)
	}
	a.notify(model.Notice{Kind: model.NoticeRun, Title: title, Body: body})
}
