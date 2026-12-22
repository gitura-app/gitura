package model

import "strings"

// Notice kinds, one per notification toggle ("notify_" + kind).
const (
	NoticeInbox    = "inbox"
	NoticeReview   = "review"
	NoticeGrill    = "grill"
	NoticeProposal = "proposal"
	NoticeRun      = "run"
)

// Notice is something an agent or a command did that the user may want a notification about: a desktop
// notification in the app, a web push in the server build. It is also the web push payload.
type Notice struct {
	// Kind is one of the Notice* constants.
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	// ID is the inbox item, guided review or design grill a click opens, or the pull request ("owner/repo#12") of reply proposals; "" opens nothing in particular.
	ID string `json:"id,omitempty"`
}

// excerptRunes caps a notice body taken from a message.
const excerptRunes = 140

// Excerpt returns the first line of markdown md, cut to a notice body's length.
func Excerpt(md string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(md), "\n")
	if r := []rune(line); len(r) > excerptRunes {
		return string(r[:excerptRunes-1]) + "…"
	}
	return line
}
