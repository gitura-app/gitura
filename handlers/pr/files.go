package pr

import (
	"strings"

	"go.laravel.com/web"

	"app/handlers/ui"
)

// Files lists the files the loaded PR changes.
func Files(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).Review().GetPRFiles())
}

// Viewed returns the loaded PR's viewed marks.
func Viewed(r *web.Request) *web.Response {
	return ui.Reply(ui.Workspace(r).Review().GetViewedFiles())
}

// File names a file of the loaded PR: Submodule is its PRFileDTO.Repo and Pointer is set for a submodule's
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
func SetViewed(r *web.Request) *web.Response {
	in, err := r.JSON[ViewedMark]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().SetFileViewed(in.Submodule, in.Path, in.Pointer, in.Viewed))
}

// Head returns a file's text at the loaded PR's head.
func Head(r *web.Request) *web.Response {
	in, err := r.Query[File]()
	if err != nil {
		return web.Fail(err)
	}
	text, err := ui.Workspace(r).Review().GetFileAtHead(in.Submodule, in.Path)
	// JSON can't carry a file that isn't UTF-8; show it as the binding did, with replacement characters.
	return ui.Reply(strings.ToValidUTF8(text, "�"), err)
}

// Diff returns a file's parsed diff.
func Diff(r *web.Request) *web.Response {
	in, err := r.Query[File]()
	if err != nil {
		return web.Fail(err)
	}
	return ui.Reply(ui.Workspace(r).Review().GetFileDiff(in.Submodule, in.Path, in.Pointer))
}
