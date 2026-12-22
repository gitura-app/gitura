package pr

import (
	"strings"

	"go.laravel.com/web"

	"app/handlers/ui"
	"app/internal/review"
)

// Files lists the files the PR changes.
func Files(_ *web.Request, s *review.Session) *web.Response {
	return ui.Reply(s.GetPRFiles())
}

// Viewed returns the PR's viewed marks.
func Viewed(_ *web.Request, s *review.Session) *web.Response {
	return ui.Reply(s.GetViewedFiles())
}

// File names a file of the PR: Submodule is its PRFileDTO.Repo and Pointer is set for a submodule's
// pointer row.
type File struct {
	Submodule string `json:"submodule"`
	Path      string `json:"path"`
	Pointer   bool   `json:"pointer"`
}

// ViewedMark marks a file viewed or not.
type ViewedMark struct {
	File
	Viewed bool `json:"viewed"`
}

// SetViewed marks or unmarks a file as viewed and answers whether its submodule's rows changed.
func SetViewed(r *web.Request, s *review.Session) *web.Response {
	in, err := r.JSON[ViewedMark]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.SetFileViewed(in.Submodule, in.Path, in.Pointer, in.Viewed))
}

// Head returns a file's text at the PR's head.
func Head(r *web.Request, s *review.Session) *web.Response {
	in, err := r.Query[File]()
	if err != nil {
		return web.Fail(err)
	}
	text, err := s.GetFileAtHead(in.Submodule, in.Path)
	// JSON can't carry a file that isn't UTF-8; show it as the binding did, with replacement characters.
	return ui.Reply(strings.ToValidUTF8(text, "�"), err)
}

// Diff returns a file's parsed diff.
func Diff(r *web.Request, s *review.Session) *web.Response {
	in, err := r.Query[File]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(s.GetFileDiff(in.Submodule, in.Path, in.Pointer))
}
