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
func (s *Session) prFileDTO(f *github.CommitFile) model.PRFileDTO {
	dto := ghapi.PRFileFromCommitFile(f)
	in := s.prSubmoduleOf[f]
	if in == nil {
		dto.Viewed = s.viewedFiles[fileID{path: dto.Filename}]
	} else {
		dto.Repo, dto.Submodule = in.path, in.path
		dto.Viewed = s.viewedFiles[fileID{repo: in.path, path: dto.Filename}]
		dto.LinesUnknown = in.TreeRef != "" && f.Patch == nil && f.GetChanges() == 0
		if in.prFileLike(f) == nil {
			dto.Viewed, dto.ViewedLocal = s.subViewedNow(in, f), true
		}
	}
	if sub := s.pointerOf(f); sub != nil {
		dto.Status, dto.Submodule, dto.SubmoduleRange = "submodule", sub.path, sub.rng
		dto.SubmoduleBackwards, dto.SubmoduleDiverged, dto.SubmoduleUnavailable = sub.Backwards, sub.Diverged, sub.Unavailable
		dto.SubmodulePR, dto.SubmodulePRURL, dto.SubmodulePRUnknown = sub.prName(), sub.pr.GetHTMLURL(), sub.prUnknown
		dto.SubmoduleViewedUnknown = sub.viewedUnknown
	}
	return dto
}

// subViewedNow reports whether f, a file of sub, carries a viewed mark kept in the app, made on its current change.
func (s *Session) subViewedNow(sub *prSubmodule, f *github.CommitFile) bool {
	fp, ok := s.subViewed[s.idOf(sub, f)]
	return ok && fp == sub.fingerprint(f)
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
func (s *Session) loadSubViewed() {
	s.subViewed = map[fileID]string{}
	if s.user == 0 {
		return
	}
	rows, err := s.listSubViewed()
	if err != nil {
		logger.L.Warn("submodule viewed marks unavailable", "err", err)
		return
	}
	for _, r := range rows {
		id := fileID{r.Submodule, r.Path, r.Pointer}
		if s.subViewedCurrent(id, r.Fingerprint) {
			s.subViewed[id] = r.Fingerprint
			continue
		}
		if err := s.deleteSubViewed(id); err != nil {
			logger.L.Warn("could not clear stale viewed mark", "path", r.Path, "err", err)
		}
	}
}

// subViewedCurrent reports whether a mark on id made on change fp still applies: the file is listed with
// that change, or the listing of its submodule or of one holding it is incomplete, so can't be checked.
func (s *Session) subViewedCurrent(id fileID, fp string) bool {
	if !s.listingComplete(id.repo) {
		return true
	}
	sub := s.prSubmodules[id.repo]
	f := s.bumpFile(sub, id.path, id.pointer)
	return f != nil && sub.fingerprint(f) == fp
}

// listingComplete reports whether the submodule at path, missing or not, and every submodule holding it list
// all they change: one holding it that failed to load leaves it unlisted, as does a truncated parent file list
// that lists none of them.
func (s *Session) listingComplete(path string) bool {
	listed := false
	for p := path; p != ""; p = p[:max(strings.LastIndex(p, "/"), 0)] {
		sub := s.prSubmodules[p]
		if sub != nil && !sub.complete() {
			return false
		}
		listed = listed || sub != nil
	}
	return listed || !s.prFilesTruncated
}

// complete reports whether s lists every file its bump changes, each with what its fingerprint needs.
func (s *prSubmodule) complete() bool {
	return !s.failed && !s.prUnknown && s.Unavailable == "" && !s.BlobsTruncated
}

// migrateSubViewed moves the viewed marks kept in the app on sub's files that sub's PR contains to that PR, if
// made on the file's current change. One made on another change is deleted, or kept while sub's listing is
// incomplete. A mark that fails to move stays in the app.
func (s *Session) migrateSubViewed(sub *prSubmodule) {
	if sub.pr == nil {
		return
	}
	for _, f := range sub.Files {
		path, id := f.GetFilename(), s.idOf(sub, f)
		fp, ok := s.subViewed[id]
		if !ok || sub.prFileLike(f) == nil {
			continue
		}
		if fp != sub.fingerprint(f) {
			s.dropStaleSubViewed(sub, id)
			continue
		}
		if err := ghapi.SetFileViewed(s.ctx, s.gitHubHTTP(), sub.pr.GetNodeID(), sub.rel(path), true); err != nil {
			logger.L.Warn("could not move a viewed mark to the submodule PR", "path", path, "err", err)
			continue
		}
		if s.viewedFiles != nil {
			s.viewedFiles[fileID{repo: sub.path, path: path}] = true
		}
		if err := s.deleteSubViewed(id); err != nil {
			logger.L.Warn("could not delete a viewed mark moved to the submodule PR", "path", path, "err", err)
			continue
		}
		delete(s.subViewed, id)
	}
}

// dropStaleSubViewed deletes the mark kept in the app on id, a file of sub, made on another change, unless sub's
// listing is incomplete.
func (s *Session) dropStaleSubViewed(sub *prSubmodule, id fileID) {
	if !sub.complete() {
		return
	}
	if err := s.deleteSubViewed(id); err != nil {
		logger.L.Warn("could not clear stale viewed mark", "path", id.path, "err", err)
		return
	}
	delete(s.subViewed, id)
}

// addSubmoduleViewed reads the viewed marks on sub's PR into those already fetched, if any.
func (s *Session) addSubmoduleViewed(sub *prSubmodule) {
	if s.viewedFiles != nil {
		s.fetchViewedOf(sub)
	}
}

// fetchViewedOf replaces sub's files' marks in viewedFiles with those on sub's PR. A failed read sets
// viewedUnknown, for retryFailedSubmodules to retry.
func (s *Session) fetchViewedOf(sub *prSubmodule) {
	sub.viewedUnknown = false
	if sub.pr == nil {
		return
	}
	marks, err := ghapi.FetchViewedFiles(s.ctx, s.gitHubHTTP(), sub.Owner, sub.Repo, sub.pr.GetNumber())
	if err != nil {
		logger.L.Warn("submodule viewed marks unavailable", "path", sub.path, "err", err)
		sub.viewedUnknown = true
		sub.backOff(err)
		return
	}
	sub.failures = 0
	// GitHub omits the files whose mark it dismissed, as on a retarget.
	for _, f := range sub.Files {
		s.viewedFiles[fileID{repo: sub.path, path: f.GetFilename()}] = marks[sub.rel(f.GetFilename())]
	}
}

// setSubmoduleFileViewed stores a viewed mark on f, a file of sub, in sub's PR, or in the app's database when
// the PR lacks it. Past submodulePRMaxAge the PR, or its absence, is checked again; rerouted reports that
// this moved the mark's destination.
func (s *Session) setSubmoduleFileViewed(sub *prSubmodule, f *github.CommitFile, viewed bool) (rerouted bool, err error) {
	path := f.GetFilename()
	if rerouted, err = s.recheckViewedRoute(sub, f); err != nil {
		return false, err
	}
	if sub.prFileLike(f) == nil {
		return rerouted, s.setAppViewed(sub, f, viewed)
	}
	if err := ghapi.SetFileViewed(s.ctx, s.gitHubHTTP(), sub.pr.GetNodeID(), sub.rel(path), viewed); err != nil {
		return false, err
	}
	if s.viewedFiles != nil {
		s.viewedFiles[fileID{repo: sub.path, path: path}] = viewed
	}
	if viewed || s.user == 0 {
		return rerouted, nil
	}
	// A mark that failed to move to the PR would show again once the PR's is gone.
	id := s.idOf(sub, f)
	if err := s.deleteSubViewed(id); err != nil {
		return false, fmt.Errorf("db: %w", err)
	}
	delete(s.subViewed, id)
	return rerouted, nil
}

// recheckViewedRoute checks sub's PR, or its absence, again past submodulePRMaxAge, and reports whether that
// changed which of sub's files the PR takes viewed marks on, or their marks on GitHub.
func (s *Session) recheckViewedRoute(sub *prSubmodule, f *github.CommitFile) (bool, error) {
	return s.rerouted(sub, func() error {
		switch {
		case sub.pr != nil && time.Since(sub.checkedAt) > submodulePRMaxAge:
			// A file missing from the cached list may have joined the PR since, so the list is read again.
			_, err := s.revalidateSubmodulePR(sub, sub.prFileLike(f) == nil)
			return err
		case sub.staleNoPR():
			s.retrySubmodulePR(sub)
		}
		return nil
	})
}

// rerouted runs recheck and reports whether it changed which of sub's files its PR takes viewed marks on,
// or their marks on GitHub.
func (s *Session) rerouted(sub *prSubmodule, recheck func() error) (bool, error) {
	before, marks := slices.Sorted(maps.Keys(sub.prFiles)), s.githubMarks(sub)
	if err := recheck(); err != nil {
		return false, err
	}
	return !slices.Equal(before, slices.Sorted(maps.Keys(sub.prFiles))) || !slices.Equal(marks, s.githubMarks(sub)), nil
}

// githubMarks are the cached GitHub viewed marks on sub's files, in sub.Files order.
func (s *Session) githubMarks(sub *prSubmodule) []bool {
	out := make([]bool, len(sub.Files))
	for i, f := range sub.Files {
		out[i] = s.viewedFiles[fileID{repo: sub.path, path: f.GetFilename()}]
	}
	return out
}

// setAppViewed stores a viewed mark on f, a file of sub, in the app's database.
func (s *Session) setAppViewed(sub *prSubmodule, f *github.CommitFile, viewed bool) error {
	if s.user == 0 {
		return fmt.Errorf("db: state database unavailable; viewed marks on %s can't be kept", sub.path)
	}
	id := s.idOf(sub, f)
	if !viewed {
		if err := s.deleteSubViewed(id); err != nil {
			return fmt.Errorf("db: %w", err)
		}
		delete(s.subViewed, id)
		return nil
	}
	fp := sub.fingerprint(f)
	if err := s.saveSubViewed(id, fp); err != nil {
		return fmt.Errorf("db: %w", err)
	}
	s.subViewed[id] = fp
	return nil
}
