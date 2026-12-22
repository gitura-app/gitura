package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// pendingReviewState returns the current in-memory pending review state.
// Returns PendingReviewDTO{HasPending: false} when no pending review exists.
func (s *Session) pendingReviewState() model.PendingReviewDTO {
	// A synced review stays pending on GitHub, its drafts all deleted or not, until a submit or discard settles it.
	if len(s.pendingComments) == 0 && s.synced == nil {
		return model.PendingReviewDTO{HasPending: false, InFlightReview: s.parentAttempt.inFlight()}
	}
	comments := make([]model.DraftCommentDTO, len(s.pendingComments))
	copy(comments, s.pendingComments)
	return model.PendingReviewDTO{
		ReviewID:       s.pendingReviewID,
		Comments:       comments,
		HasPending:     true,
		HeadSHA:        s.parentHeadSHA(),
		InFlightReview: s.parentAttempt.inFlight(),
	}
}

// SyncPendingReview queries GitHub for any PENDING review on the current PR
// that belongs to the authenticated user, and restores in-memory state from it.
// This recovers pending-review state across app restarts. If in-memory state
// already exists it is returned immediately without a network call.
// GitHub only returns PENDING reviews to their own author, so any PENDING entry
// in the list is guaranteed to belong to us.
// Error prefix: "auth:" — no client; "notfound:" — PR absent; "github:" — API error.
func (s *Session) SyncPendingReview() (model.PendingReviewDTO, error) {
	if s.local.Load() != nil {
		s.prMu.Lock()
		defer s.prMu.Unlock()
		return s.pendingReviewState(), nil
	}
	if err := s.lockLoaded(); err != nil {
		return model.PendingReviewDTO{}, err
	}
	defer s.prMu.Unlock()

	// If we already have local state, return it directly.
	if len(s.pendingComments) > 0 || s.parentAttempt != nil || s.synced != nil {
		return s.pendingReviewState(), nil
	}
	return s.restorePendingReview()
}

// restorePendingReview loads the user's PENDING review on the loaded PR from GitHub into memory.
func (s *Session) restorePendingReview() (model.PendingReviewDTO, error) {
	pending, err := s.findPendingReview(s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return model.PendingReviewDTO{}, fmt.Errorf("github: list reviews: %w", err)
	}
	if pending == nil {
		return model.PendingReviewDTO{HasPending: false}, nil
	}
	reviewID, reviewCommit := pending.GetID(), pending.GetCommitID()

	drafts, err := ghapi.FetchPendingReviewDrafts(
		s.ctx, s.gitHubHTTP(), s.prOwner, s.prRepo, s.prNumber, reviewID,
	)
	if err != nil {
		// Adopted without all its comments, the review would hide those it lacks until it is submitted.
		return model.PendingReviewDTO{}, err
	}
	if err := s.loadPRFiles(); err != nil {
		return model.PendingReviewDTO{}, err
	}
	s.pendingReviewID = reviewID
	s.pendingHeadSHA = reviewCommit
	s.adoptSynced(pending, drafts)
	// Adopted, it is edited in place, no longer an orphan for a submit to delete.
	s.orphans = slices.DeleteFunc(s.orphans, func(o orphanReview) bool { return o == orphanReview{s.prOwner, s.prRepo, s.prNumber, reviewID} })
	s.pendingComments = nil
	for _, d := range drafts {
		d.Pointer = s.restoredOnPointer(d)
		s.pendingComments = append(s.pendingComments, s.withID(d))
	}

	dtos := make([]model.DraftCommentDTO, len(s.pendingComments))
	copy(dtos, s.pendingComments)
	logger.L.Info("SyncPendingReview: restored pending review", "review_id", reviewID, "comments", len(dtos))
	return model.PendingReviewDTO{
		ReviewID:   reviewID,
		Comments:   dtos,
		HasPending: true,
		HeadSHA:    s.pendingHeadSHA,
	}, nil
}

// restoredOnPointer reports whether d, a draft restored from GitHub on the loaded PR's own files, is on a pointer
// row. GitHub keeps no row kind, so between a pointer row and a file at its path the one whose hunks alone hold d's
// lines wins, then the pointer if d sits on a "Subproject commit" line, else the file. Callers hold prMu.
func (s *Session) restoredOnPointer(d model.DraftCommentDTO) bool {
	var rows []*github.CommitFile
	for _, f := range s.prFilesCache {
		if s.prSubmoduleOf[f] == nil && f.GetFilename() == d.Path {
			rows = append(rows, f)
		}
	}
	if len(rows) == 1 {
		return s.pointerOf(rows[0]) != nil
	}
	if d.Line == 0 {
		return false
	}
	rows = slices.DeleteFunc(rows, func(f *github.CommitFile) bool { return !draftInHunks(d, ghapi.ParseCommitFileDiff(f).Hunks) })
	if len(rows) == 1 {
		return s.pointerOf(rows[0]) != nil
	}
	return len(rows) > 1 && endsOnPointerLine(d.DiffHunk)
}

// endsOnPointerLine reports whether the last line of hunk is a "Subproject commit" line.
func endsOnPointerLine(hunk string) bool {
	last := hunk[strings.LastIndex(hunk, "\n")+1:]
	return len(last) > 0 && strings.HasPrefix(last[1:], "Subproject commit ")
}

// DiscardPendingReview clears the local pending review state and deletes from GitHub the synced
// pending review and those failed submits left, if any are still pending.
// Error prefix: "auth:" — no client; "github:" — API error, the drafts are kept.
//
// session is the local review it is, 0 for a pull request's.
func (s *Session) DiscardPendingReview(session int64) error {
	if err := s.lockDrafts(session); err != nil {
		return err
	}
	defer s.prMu.Unlock()
	return s.discardPendingReview()
}

// discardPendingReview is DiscardPendingReview for callers holding prMu. A review it can't read or delete
// stays remembered, with the drafts, for the next discard or submit.
func (s *Session) discardPendingReview() error {
	if err := s.findUnknownPending(); err != nil {
		return err
	}
	remembered := s.rememberedPending()
	if len(remembered) > 0 && s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	var kept []orphanReview
	var errs []error
	for _, p := range remembered {
		if err := s.dropIfPending(p); err != nil {
			kept, errs = append(kept, p), append(errs, err)
		}
	}
	if len(kept) > 0 {
		if slices.ContainsFunc(kept, s.isSynced) {
			// Still synced, it is read again before the next try deletes it, so what GitHub gains meanwhile is seen.
			kept = slices.DeleteFunc(kept, s.isSynced)
		} else {
			s.unlinkSynced(nil)
		}
		s.orphans = kept
		return errors.Join(errs...)
	}
	s.resetDrafts()
	logger.L.Info("DiscardPendingReview: cleared state")
	return nil
}

// rememberedPending lists the pending reviews this app may have left on GitHub: the loaded PR's, the orphans,
// and those whose submit has an unknown outcome.
func (s *Session) rememberedPending() []orphanReview {
	all := slices.Clone(s.orphans)
	if s.pendingReviewID != 0 {
		all = append(all, orphanReview{s.prOwner, s.prRepo, s.prNumber, s.pendingReviewID})
	}
	for _, u := range s.attempts() {
		if u.pending != nil && !slices.Contains(all, *u.pending) {
			all = append(all, *u.pending)
		}
	}
	return all
}

// dropIfPending deletes review p if it is still pending; one gone or submitted is left alone.
func (s *Session) dropIfPending(p orphanReview) error {
	r, gone, err := s.readReview(p)
	switch {
	case gone:
		return nil
	case err != nil:
		return fmt.Errorf("github: check pending review %d on %s/%s#%d: %w", p.id, p.owner, p.repo, p.number, err)
	case r.GetState() != "PENDING":
		return nil
	}
	return s.deletePendingReview(p.owner, p.repo, p.number, p.id)
}
