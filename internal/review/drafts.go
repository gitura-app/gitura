package review

import (
	"fmt"
	"slices"
	"strings"

	"app/internal/logger"
	"app/internal/model"
)

// AddDraftComment adds a comment to the local pending review batch.
// Comments are stored in-memory only; no GitHub API calls are made during
// the draft phase. All comments are submitted together by SubmitReview.
// The comment's Submodule names the repository of the file commented on, as its FileKeyDTO does.
// Error prefix: "auth:" — no client; "notfound:" — PR absent; "conflict:" — drafts on an older commit;
// "validation:" — Submodule is not a submodule the loaded change has that file in.
func (s *Session) AddDraftComment(comment model.DraftCommentDTO) (model.PendingReviewDTO, error) {
	if s.prNumber != 0 && s.ghClient() != nil {
		if err := s.ensureLoaded(); err != nil {
			return model.PendingReviewDTO{}, err
		}
	}
	s.prMu.Lock()
	defer s.prMu.Unlock()
	if err := s.draftTarget(&comment); err != nil {
		return model.PendingReviewDTO{}, err
	}
	s.pendingComments = append(s.pendingComments, s.withID(comment))
	logger.L.Info("AddDraftComment (local)", "path", comment.Path, "line", comment.Line, "total", len(s.pendingComments))
	return s.pendingReviewState(), nil
}

// draftTarget checks that comment was written on this Session's pull request, or on the checkout now open, which
// another may have replaced while the call was on its way, and that it can join its drafts. Callers hold prMu.
func (s *Session) draftTarget(comment *model.DraftCommentDTO) error {
	l := s.local.Load()
	if l == nil {
		if comment.Session != 0 {
			return errLocalGone
		}
		return s.prDraft(comment)
	}
	if comment.HeadSHA != "" || (comment.Session != 0 && comment.Session != l.session) {
		return fmt.Errorf("conflict: the change this comment was written on is no longer open")
	}
	return l.checkSubmodule(*comment)
}

// withID is d numbered as a new pending draft.
func (s *Session) withID(d model.DraftCommentDTO) model.DraftCommentDTO {
	s.draftSeq++
	d.ID = s.draftSeq
	return d
}

// checkCommentHead rejects a comment written against another head than the loaded PR's. Callers hold prMu.
func (s *Session) checkCommentHead(comment model.DraftCommentDTO) error {
	if comment.HeadSHA != "" && comment.HeadSHA != s.prCache.HeadSHA {
		return fmt.Errorf("conflict: the pull request changed while the comment was being added; reload and try again")
	}
	return nil
}

// prDraft checks that comment can join the loaded PR's drafts and records its submodule's bump. Callers hold prMu.
func (s *Session) prDraft(comment *model.DraftCommentDTO) error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return errNoLocal
	}
	if err := s.checkCommentHead(*comment); err != nil {
		return err
	}
	if err := s.loadPRFiles(); err != nil {
		return err
	}
	if head := s.parentHeadSHA(); comment.Submodule == "" && head != "" && head != s.prCache.HeadSHA {
		// One review has one commit_id; mixing line numbers from two commits would misplace or reject comments.
		return fmt.Errorf("conflict: pending comments were written against an older commit; submit or discard them first")
	}
	sub, err := s.commentSubmodule(*comment)
	if err != nil {
		return err
	}
	comment.Bump = sub.bump()
	if sub == nil {
		s.pendingHeadSHA = s.prCache.HeadSHA
	}
	return nil
}

// parentHeadSHA is the commit the pending drafts on the loaded PR's own files were written on, "" when there are
// none: drafts on submodule files are pinned to their bump instead.
func (s *Session) parentHeadSHA() string {
	// A synced review stays on its commit, its drafts deleted or not.
	if s.synced == nil && !slices.ContainsFunc(s.pendingComments, func(d model.DraftCommentDTO) bool { return d.Submodule == "" }) {
		return ""
	}
	return s.pendingHeadSHA
}

// commentSubmodule returns the bump comment.Submodule names, nil for a comment on the loaded PR's own file.
// Callers hold prMu.
func (s *Session) commentSubmodule(comment model.DraftCommentDTO) (*prSubmodule, error) {
	if comment.Submodule == "" {
		return nil, nil
	}
	sub := s.prSubmodules[comment.Submodule]
	if comment.Range != "" && (sub == nil || comment.Range != sub.rng) {
		return nil, fmt.Errorf("conflict: submodule %s changed while the comment was being added; reload and try again", comment.Submodule)
	}
	if s.bumpFile(sub, comment.Path, comment.Pointer) == nil {
		return nil, fmt.Errorf("validation: %q is not a file this pull request changes in submodule %q", comment.Path, comment.Submodule)
	}
	return sub, nil
}

// lockDrafts takes prMu for a change to the drafts of local review session, 0 for a pull request's. It refuses one
// that another checkout replaced while the call was on its way; else the caller releases the lock.
func (s *Session) lockDrafts(session int64) error {
	s.prMu.Lock()
	if session == 0 {
		return nil
	}
	if err := s.CheckLocal(session); err != nil {
		s.prMu.Unlock()
		return err
	}
	return nil
}

// UpdateDraftComment replaces the body of the pending draft at index, provided it still reads expected; session is
// the local review it is in, 0 for a pull request's.
// Error prefixes: "validation:" — empty body; "conflict:" — draft moved or changed, or its last submit may
// have reached GitHub.
func (s *Session) UpdateDraftComment(session int64, index int, expected, body string) (model.PendingReviewDTO, error) {
	if strings.TrimSpace(body) == "" {
		return model.PendingReviewDTO{}, fmt.Errorf("validation: comment body is empty")
	}
	if err := s.lockDrafts(session); err != nil {
		return model.PendingReviewDTO{}, err
	}
	defer s.prMu.Unlock()
	if err := s.checkDraft(index, expected); err != nil {
		return model.PendingReviewDTO{}, err
	}
	s.pendingComments[index].Body = body
	return s.pendingReviewState(), nil
}

// DeleteDraftComment removes the pending draft at index, provided it still reads expected; session is as
// UpdateDraftComment's.
// Removing the last draft discards the whole pending review, unless a synced one changed on GitHub since it
// was loaded: its changes are then merged into the drafts and it is kept.
// Error prefixes: "conflict:" — draft moved or changed, its last submit may have reached GitHub, or the
// synced review changed on GitHub; "github:" — API error.
func (s *Session) DeleteDraftComment(session int64, index int, expected string) (model.PendingReviewDTO, error) {
	if err := s.lockDrafts(session); err != nil {
		return model.PendingReviewDTO{}, err
	}
	defer s.prMu.Unlock()
	if err := s.checkDraft(index, expected); err != nil {
		return model.PendingReviewDTO{}, err
	}
	if len(s.pendingComments) == 1 {
		if kept, err := s.keepChangedSynced(s.pendingComments[index].ID, expected); kept || err != nil {
			return s.pendingReviewState(), err
		}
		// Otherwise a synced GitHub pending review would be restored, comment and all, on the next sync.
		if err := s.discardPendingReview(); err != nil {
			return model.PendingReviewDTO{}, err
		}
		return model.PendingReviewDTO{}, nil
	}
	s.pendingComments = slices.Delete(s.pendingComments, index, index+1)
	return s.pendingReviewState(), nil
}

func (s *Session) checkDraft(index int, expected string) error {
	if index < 0 || index >= len(s.pendingComments) || s.pendingComments[index].Body != expected {
		return fmt.Errorf("conflict: pending comment changed; reload and try again")
	}
	if s.uncertain[s.pendingComments[index].ID] != nil {
		return errFrozen
	}
	return nil
}
