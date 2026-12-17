package review

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// prFileDTO is f as the Files list shows it, submodule fields and viewed mark included. A GitHub viewed mark is
// per path, so a pointer row and a regular file at its path share it.
func (a *Session) prFileDTO(f *github.CommitFile) model.PRFileDTO {
	dto := ghapi.PRFileFromCommitFile(f)
	in := a.prSubmoduleOf[f]
	if in == nil {
		dto.Viewed = a.viewedFiles[fileID{path: dto.Filename}]
	} else {
		dto.Repo, dto.Submodule = in.path, in.path
		dto.Viewed = a.viewedFiles[fileID{repo: in.path, path: dto.Filename}]
		dto.LinesUnknown = in.TreeRef != "" && f.Patch == nil && f.GetChanges() == 0
		if in.prFileLike(f) == nil {
			dto.Viewed, dto.ViewedLocal = a.subViewedNow(in, f), true
		}
	}
	if s := a.pointerOf(f); s != nil {
		dto.Status, dto.Submodule, dto.SubmoduleRange = "submodule", s.path, s.rng
		dto.SubmoduleBackwards, dto.SubmoduleDiverged, dto.SubmoduleUnavailable = s.Backwards, s.Diverged, s.Unavailable
		dto.SubmodulePR, dto.SubmodulePRURL, dto.SubmodulePRUnknown = s.prName(), s.pr.GetHTMLURL(), s.prUnknown
		dto.SubmoduleViewedUnknown = s.viewedUnknown
	}
	return dto
}

// subViewedNow reports whether f, a file of s, carries a viewed mark kept in the app, made on its current change.
func (a *Session) subViewedNow(s *prSubmodule, f *github.CommitFile) bool {
	fp, ok := a.subViewed[a.idOf(s, f)]
	return ok && fp == s.fingerprint(f)
}

// fingerprint identifies the change to f, a file of s: its patch, or without one (a binary file) its old
// and new blobs, and its modes when they change.
func (s *prSubmodule) fingerprint(f *github.CommitFile) string {
	parts := []string{f.GetSHA(), f.GetStatus(), f.GetPreviousFilename()}
	switch {
	case s.TreeRef != "":
		// A whole-tree file is added or removed, so its blob is all there is; its patch loads later.
	case f.GetPatch() != "":
		parts = append(parts, f.GetPatch())
	default:
		parts = append(parts, s.OldSHAs[f.GetFilename()])
	}
	if m := s.modeChange(f); m != "" {
		parts = append(parts, m)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// regularMode is a regular file's git mode.
const regularMode = "100644"

// modeChange is f's old and new modes when they differ, a side where f is absent counting as a regular file:
// adding nothing otherwise keeps the fingerprints of marks stored before modes counted. An unknown mode, as
// off a truncated tree, counts as unchanged; a gitlink's pointer patch already tells it apart.
func (s *prSubmodule) modeChange(f *github.CommitFile) string {
	m := s.Modes[f.GetFilename()]
	switch f.GetStatus() {
	case "added":
		m[0] = regularMode
	case "removed":
		m[1] = regularMode
	}
	if m[0] == "" || m[1] == "" || m[0] == m[1] || slices.Contains(m[:], "160000") {
		return ""
	}
	return m[0] + " " + m[1]
}

// loadSubViewed reads the loaded PR's viewed marks kept in the app, deleting those whose file changed since
// or is no longer listed. Failures leave the marks unread: they only decorate the file list.
func (a *Session) loadSubViewed() {
	a.subViewed = map[fileID]string{}
	if a.user == 0 {
		return
	}
	rows, err := a.listSubViewed()
	if err != nil {
		logger.L.Warn("submodule viewed marks unavailable", "err", err)
		return
	}
	for _, r := range rows {
		id := fileID{r.Submodule, r.Path, r.Pointer}
		if a.subViewedCurrent(id, r.Fingerprint) {
			a.subViewed[id] = r.Fingerprint
			continue
		}
		if err := a.deleteSubViewed(id); err != nil {
			logger.L.Warn("could not clear stale viewed mark", "path", r.Path, "err", err)
		}
	}
}

// subViewedCurrent reports whether a mark on id made on change fp still applies: the file is listed with
// that change, or the listing of its submodule or of one holding it is incomplete, so can't be checked.
func (a *Session) subViewedCurrent(id fileID, fp string) bool {
	if !a.listingComplete(id.repo) {
		return true
	}
	s := a.prSubmodules[id.repo]
	f := a.bumpFile(s, id.path, id.pointer)
	return f != nil && s.fingerprint(f) == fp
}

// listingComplete reports whether the submodule at path, missing or not, and every submodule holding it list
// all they change: one holding it that failed to load leaves it unlisted, as does a truncated parent file list
// that lists none of them.
func (a *Session) listingComplete(path string) bool {
	listed := false
	for p := path; p != ""; p = p[:max(strings.LastIndex(p, "/"), 0)] {
		s := a.prSubmodules[p]
		if s != nil && !s.complete() {
			return false
		}
		listed = listed || s != nil
	}
	return listed || !a.prFilesTruncated
}

// complete reports whether s lists every file its bump changes, each with what its fingerprint needs.
func (s *prSubmodule) complete() bool {
	return !s.failed && !s.prUnknown && s.Unavailable == "" && !s.BlobsTruncated
}

// migrateSubViewed moves the viewed marks kept in the app on s's files that s's PR contains to that PR, if
// made on the file's current change. One made on another change is deleted, or kept while s's listing is
// incomplete. A mark that fails to move stays in the app.
func (a *Session) migrateSubViewed(s *prSubmodule) {
	if s.pr == nil {
		return
	}
	for _, f := range s.Files {
		path, id := f.GetFilename(), a.idOf(s, f)
		fp, ok := a.subViewed[id]
		if !ok || s.prFileLike(f) == nil {
			continue
		}
		if fp != s.fingerprint(f) {
			a.dropStaleSubViewed(s, id)
			continue
		}
		if err := ghapi.SetFileViewed(a.ctx, a.gitHubHTTP(), s.pr.GetNodeID(), s.rel(path), true); err != nil {
			logger.L.Warn("could not move a viewed mark to the submodule PR", "path", path, "err", err)
			continue
		}
		if a.viewedFiles != nil {
			a.viewedFiles[fileID{repo: s.path, path: path}] = true
		}
		if err := a.deleteSubViewed(id); err != nil {
			logger.L.Warn("could not delete a viewed mark moved to the submodule PR", "path", path, "err", err)
			continue
		}
		delete(a.subViewed, id)
	}
}

// dropStaleSubViewed deletes the mark kept in the app on id, a file of s, made on another change, unless s's
// listing is incomplete.
func (a *Session) dropStaleSubViewed(s *prSubmodule, id fileID) {
	if !s.complete() {
		return
	}
	if err := a.deleteSubViewed(id); err != nil {
		logger.L.Warn("could not clear stale viewed mark", "path", id.path, "err", err)
		return
	}
	delete(a.subViewed, id)
}

// addSubmoduleViewed reads the viewed marks on s's PR into those already fetched, if any.
func (a *Session) addSubmoduleViewed(s *prSubmodule) {
	if a.viewedFiles != nil {
		a.fetchViewedOf(s)
	}
}

// fetchViewedOf replaces s's files' marks in viewedFiles with those on s's PR. A failed read sets
// viewedUnknown, for retryFailedSubmodules to retry.
func (a *Session) fetchViewedOf(s *prSubmodule) {
	s.viewedUnknown = false
	if s.pr == nil {
		return
	}
	marks, err := ghapi.FetchViewedFiles(a.ctx, a.gitHubHTTP(), s.Owner, s.Repo, s.pr.GetNumber())
	if err != nil {
		logger.L.Warn("submodule viewed marks unavailable", "path", s.path, "err", err)
		s.viewedUnknown = true
		s.backOff(err)
		return
	}
	s.failures = 0
	// GitHub omits the files whose mark it dismissed, as on a retarget.
	for _, f := range s.Files {
		a.viewedFiles[fileID{repo: s.path, path: f.GetFilename()}] = marks[s.rel(f.GetFilename())]
	}
}

// setSubmoduleFileViewed stores a viewed mark on f, a file of s, in s's PR, or in the app's database when
// the PR lacks it. Past submodulePRMaxAge the PR, or its absence, is checked again; rerouted reports that
// this moved the mark's destination.
func (a *Session) setSubmoduleFileViewed(s *prSubmodule, f *github.CommitFile, viewed bool) (rerouted bool, err error) {
	path := f.GetFilename()
	if rerouted, err = a.recheckViewedRoute(s, f); err != nil {
		return false, err
	}
	if s.prFileLike(f) == nil {
		return rerouted, a.setAppViewed(s, f, viewed)
	}
	if err := ghapi.SetFileViewed(a.ctx, a.gitHubHTTP(), s.pr.GetNodeID(), s.rel(path), viewed); err != nil {
		return false, err
	}
	if a.viewedFiles != nil {
		a.viewedFiles[fileID{repo: s.path, path: path}] = viewed
	}
	if viewed || a.user == 0 {
		return rerouted, nil
	}
	// A mark that failed to move to the PR would show again once the PR's is gone.
	id := a.idOf(s, f)
	if err := a.deleteSubViewed(id); err != nil {
		return false, fmt.Errorf("db: %w", err)
	}
	delete(a.subViewed, id)
	return rerouted, nil
}

// recheckViewedRoute checks s's PR, or its absence, again past submodulePRMaxAge, and reports whether that
// changed which of s's files the PR takes viewed marks on, or their marks on GitHub.
func (a *Session) recheckViewedRoute(s *prSubmodule, f *github.CommitFile) (bool, error) {
	return a.rerouted(s, func() error {
		switch {
		case s.pr != nil && time.Since(s.checkedAt) > submodulePRMaxAge:
			// A file missing from the cached list may have joined the PR since, so the list is read again.
			_, err := a.revalidateSubmodulePR(s, s.prFileLike(f) == nil)
			return err
		case s.staleNoPR():
			a.retrySubmodulePR(s)
		}
		return nil
	})
}

// rerouted runs recheck and reports whether it changed which of s's files its PR takes viewed marks on,
// or their marks on GitHub.
func (a *Session) rerouted(s *prSubmodule, recheck func() error) (bool, error) {
	before, marks := slices.Sorted(maps.Keys(s.prFiles)), a.githubMarks(s)
	if err := recheck(); err != nil {
		return false, err
	}
	return !slices.Equal(before, slices.Sorted(maps.Keys(s.prFiles))) || !slices.Equal(marks, a.githubMarks(s)), nil
}

// githubMarks are the cached GitHub viewed marks on s's files, in s.Files order.
func (a *Session) githubMarks(s *prSubmodule) []bool {
	out := make([]bool, len(s.Files))
	for i, f := range s.Files {
		out[i] = a.viewedFiles[fileID{repo: s.path, path: f.GetFilename()}]
	}
	return out
}

// setAppViewed stores a viewed mark on f, a file of s, in the app's database.
func (a *Session) setAppViewed(s *prSubmodule, f *github.CommitFile, viewed bool) error {
	if a.user == 0 {
		return fmt.Errorf("db: state database unavailable; viewed marks on %s can't be kept", s.path)
	}
	id := a.idOf(s, f)
	if !viewed {
		if err := a.deleteSubViewed(id); err != nil {
			return fmt.Errorf("db: %w", err)
		}
		delete(a.subViewed, id)
		return nil
	}
	fp := s.fingerprint(f)
	if err := a.saveSubViewed(id, fp); err != nil {
		return fmt.Errorf("db: %w", err)
	}
	a.subViewed[id] = fp
	return nil
}
