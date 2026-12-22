package review

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// syncedReview is the pending review gitura loaded from GitHub. A submit edits it in place and never deletes it,
// so comments only GitHub holds are never at risk.
type syncedReview struct {
	id     int64
	nodeID string
	// commit is the commit the review is on; drafts on the loaded PR's own files must be written on it.
	commit string
	// known maps each of the review's comments, by node ID, to its body as gitura last read or wrote it on GitHub.
	known map[string]string
	// unsure are writes that failed but that GitHub may have applied; the next read of the review settles them.
	unsure []syncedWrite
}

type writeKind int

const (
	addWrite writeKind = iota
	updateWrite
	deleteWrite
)

// syncedWrite is one change to the synced review: add sends draft, update sets comment remoteID to body, delete
// deletes comment remoteID.
type syncedWrite struct {
	kind     writeKind
	remoteID string
	body     string
	draft    model.DraftCommentDTO
}

// errSyncedChanged stops a submit that found the synced review changed on GitHub: the changes are merged into the
// drafts for the reviewer to see before anything is sent.
var errSyncedChanged = errors.New("conflict: your pending review changed on GitHub since gitura loaded it; the changes are loaded here, check them and submit again")

// errSyncedChangedKept stops a discard of the synced review that found it changed on GitHub, likewise.
var errSyncedChangedKept = errors.New("conflict: your pending review changed on GitHub since gitura loaded it; the changes are loaded here, so it was kept")

var (
	errSyncedGone      = errors.New("conflict: your pending review was deleted on GitHub; your comments are still here, submit again to post them as a new review")
	errSyncedSubmitted = errors.New("conflict: your pending review was submitted on GitHub; comments you added or changed here since are still pending")
)

// keepChangedSynced reads the synced review again before deleting draft id, its last, discards it, which would
// lose what GitHub gained since it was loaded. When GitHub changed it, the merged drafts stay without the one
// deleted, unless GitHub edited that one too, and kept reports whether any are left to keep the review for.
// Any other error leaves everything as it was. Callers hold prMu.
func (s *Session) keepChangedSynced(id int64, body string) (kept bool, err error) {
	if s.synced == nil {
		return false, nil
	}
	err = s.refreshSynced()
	switch {
	case err == nil:
		return false, nil
	case !errors.Is(err, errSyncedChanged) && !errors.Is(err, errSyncedGone) && !errors.Is(err, errSyncedSubmitted):
		return false, err
	}
	s.pendingComments = slices.DeleteFunc(s.pendingComments, func(d model.DraftCommentDTO) bool { return d.ID == id && d.Body == body })
	if errors.Is(err, errSyncedChanged) && len(s.pendingComments) > 0 {
		return true, errSyncedChangedKept
	}
	return false, nil
}

// adoptSynced makes review, read from GitHub with drafts, the synced review. Callers hold prMu.
func (s *Session) adoptSynced(review *github.PullRequestReview, drafts []model.DraftCommentDTO) {
	known := make(map[string]string, len(drafts))
	for _, d := range drafts {
		known[d.RemoteID] = d.Body
	}
	s.synced = &syncedReview{id: review.GetID(), nodeID: review.GetNodeID(), commit: review.GetCommitID(), known: known}
}

// refreshSynced reads the synced review again before a submit. Writes of unknown outcome are settled first; any
// other change on GitHub is merged into the drafts and stops the submit with errSyncedChanged, as does the review
// being deleted or submitted on GitHub, after which the drafts are kept as a new review. Nothing is written.
// Callers hold prMu.
func (s *Session) refreshSynced() error {
	sr := s.synced
	if sr == nil {
		return nil
	}
	r, gone, err := s.readReview(orphanReview{s.prOwner, s.prRepo, s.prNumber, sr.id})
	switch {
	case err != nil:
		return fmt.Errorf("github: read your pending review: %w", err)
	case gone:
		s.unlinkSynced(nil)
		return errSyncedGone
	}
	got, err := ghapi.FetchPendingReviewDrafts(s.ctx, s.gitHubHTTP(), s.prOwner, s.prRepo, s.prNumber, sr.id)
	if r.GetState() != "PENDING" {
		if err != nil && !errors.Is(err, ghapi.ErrUnheldComments) {
			return err
		}
		// Writes of unknown outcome that reached GitHub were published too, so they mustn't go again.
		// shortcut: a comment past the first 100 of its thread isn't read, so its draft stays to be posted again;
		// page through the thread if that ever matters.
		s.settleUnsure(got)
		s.unlinkSynced(remoteBodies(got))
		return errSyncedSubmitted
	}
	if err != nil {
		return err
	}
	s.settleUnsure(got)
	if s.mergeRemote(got) {
		logger.L.Info("SubmitReview: pending review changed on GitHub, merged", "review_id", sr.id)
		return errSyncedChanged
	}
	return nil
}

func remoteBodies(got []model.DraftCommentDTO) map[string]string {
	bodies := make(map[string]string, len(got))
	for _, c := range got {
		bodies[c.RemoteID] = c.Body
	}
	return bodies
}

// unlinkSynced forgets the synced review, which GitHub no longer has pending. Drafts that went out with it as
// published, by comment node ID to body, leave; the rest stay as drafts of a new review. Callers hold prMu.
func (s *Session) unlinkSynced(published map[string]string) {
	s.synced, s.pendingReviewID = nil, 0
	s.pendingComments = slices.DeleteFunc(s.pendingComments, func(d model.DraftCommentDTO) bool {
		body, ok := published[d.RemoteID]
		return ok && body == d.Body
	})
	for i := range s.pendingComments {
		s.pendingComments[i].RemoteID = ""
	}
}

// settleUnsure settles the synced review's writes of unknown outcome against got, its comments now: an add found
// there is linked to its draft, and an edit or delete found applied is recorded. Callers hold prMu.
func (s *Session) settleUnsure(got []model.DraftCommentDTO) {
	sr := s.synced
	byID := remoteByID(got)
	for _, w := range sr.unsure {
		switch w.kind {
		case updateWrite:
			if c, ok := byID[w.remoteID]; ok && c.Body == w.body {
				sr.known[w.remoteID] = w.body
			}
		case deleteWrite:
			if _, ok := byID[w.remoteID]; !ok {
				delete(sr.known, w.remoteID)
			}
		case addWrite:
			i := slices.IndexFunc(got, func(c model.DraftCommentDTO) bool {
				_, known := sr.known[c.RemoteID]
				return !known && samePlace(c, w.draft)
			})
			if i >= 0 {
				sr.known[got[i].RemoteID] = got[i].Body
				s.link(w.draft.ID, got[i].RemoteID)
			}
		}
	}
	sr.unsure = nil
}

// mergeRemote merges into the drafts what changed in the synced review on GitHub since gitura last read or wrote
// it, got being its comments now, and reports whether anything did. Nothing is lost on either side: a comment
// edited both here and there keeps the edit here and gains a draft with GitHub's, and one deleted on one side but
// edited on the other stays. Callers hold prMu.
func (s *Session) mergeRemote(got []model.DraftCommentDTO) bool {
	sr := s.synced
	added, drop, changed := s.mergeKnown(remoteByID(got))
	for _, c := range got {
		if _, known := sr.known[c.RemoteID]; !known {
			changed = true
			sr.known[c.RemoteID] = c.Body
			added = append(added, c)
		}
	}
	s.pendingComments = slices.DeleteFunc(s.pendingComments, func(d model.DraftCommentDTO) bool { return drop[d.ID] })
	for _, d := range added {
		d.Pointer = s.restoredOnPointer(d)
		s.pendingComments = append(s.pendingComments, s.withID(d))
	}
	return changed
}

// mergeKnown merges the changes GitHub made to the comments gitura knew of, byID being the review's comments now,
// returning the drafts to add, the IDs of the drafts to drop and whether anything changed. Callers hold prMu.
func (s *Session) mergeKnown(byID map[string]model.DraftCommentDTO) (added []model.DraftCommentDTO, drop map[int64]bool, changed bool) {
	sr := s.synced
	local := map[string]int{}
	for i, d := range s.pendingComments {
		if d.RemoteID != "" {
			local[d.RemoteID] = i
		}
	}
	drop = map[int64]bool{}
	for _, id := range slices.Sorted(maps.Keys(sr.known)) {
		base := sr.known[id]
		c, there := byID[id]
		if there && c.Body == base {
			continue
		}
		changed = true
		if there {
			sr.known[id] = c.Body
		} else {
			delete(sr.known, id)
		}
		i, linked := local[id]
		if !linked {
			if there {
				added = append(added, c)
			}
			continue
		}
		add, gone := mergeLinked(&s.pendingComments[i], base, c, there)
		added = append(added, add...)
		if gone {
			drop[s.pendingComments[i].ID] = true
		}
	}
	return added, drop, changed
}

// mergeLinked merges GitHub's change to a comment last seen with body base, now c or gone when !there, into d,
// the draft linked to it, returning a draft to add and whether d goes.
func mergeLinked(d *model.DraftCommentDTO, base string, c model.DraftCommentDTO, there bool) (add []model.DraftCommentDTO, drop bool) {
	switch {
	case !there && d.Body == base:
		return nil, true
	case !there:
		d.RemoteID = ""
	case d.Body == base:
		d.Body = c.Body
	case d.Body != c.Body:
		c.RemoteID = ""
		return []model.DraftCommentDTO{c}, false
	}
	return nil, false
}

// submitSynced submits the synced review with req's verdict and text after making it hold comments, the drafts
// on the loaded PR's own files: comments whose drafts were deleted here go, edited ones are updated and new
// drafts are added. Callers hold prMu.
func (s *Session) submitSynced(req model.ReviewSubmitRequest, comments []model.DraftCommentDTO) (*github.PullRequestReview, error) {
	sr := s.synced
	if err := s.writeSynced(comments); err != nil {
		return nil, err
	}
	return s.submitPending(orphanReview{s.prOwner, s.prRepo, s.prNumber, sr.id}, github.PullRequestSubmitReviewRequest{Body: &req.Body, Event: req.Verdict})
}

// writeSynced makes the synced review hold comments and nothing else. Callers hold prMu.
func (s *Session) writeSynced(comments []model.DraftCommentDTO) error {
	sr := s.synced
	kept := map[string]bool{}
	for _, d := range comments {
		kept[d.RemoteID] = true
	}
	var writes []syncedWrite
	for _, id := range slices.Sorted(maps.Keys(sr.known)) {
		if !kept[id] {
			writes = append(writes, syncedWrite{kind: deleteWrite, remoteID: id})
		}
	}
	for _, d := range comments {
		switch {
		case d.RemoteID == "":
			writes = append(writes, syncedWrite{kind: addWrite, draft: d})
		case d.Body != sr.known[d.RemoteID]:
			writes = append(writes, syncedWrite{kind: updateWrite, remoteID: d.RemoteID, body: d.Body})
		}
	}
	for _, w := range writes {
		if err := s.applySynced(w); err != nil {
			return err
		}
	}
	return nil
}

// applySynced makes write w to the synced review, recording bodies as GitHub stored them. One that fails is kept
// for the next read of the review to settle, since GitHub may have applied it. Callers hold prMu.
func (s *Session) applySynced(w syncedWrite) error {
	sr, httpClient := s.synced, s.gitHubHTTP()
	var err error
	switch w.kind {
	case deleteWrite:
		if err = ghapi.DeleteReviewComment(s.ctx, httpClient, w.remoteID); err == nil {
			delete(sr.known, w.remoteID)
		}
	case updateWrite:
		var c ghapi.ReviewComment
		if c, err = ghapi.UpdateReviewComment(s.ctx, httpClient, w.remoteID, w.body); err == nil {
			sr.known[w.remoteID] = c.Body
		}
	case addWrite:
		var c ghapi.ReviewComment
		if w.draft.ThreadID != "" {
			c, err = ghapi.AddReviewThreadReply(s.ctx, httpClient, sr.nodeID, w.draft.ThreadID, w.draft.Body)
		} else {
			c, err = ghapi.AddReviewThread(s.ctx, httpClient, sr.nodeID, w.draft)
		}
		if err == nil {
			sr.known[c.ID] = c.Body
			s.link(w.draft.ID, c.ID)
		}
	}
	if err != nil {
		sr.unsure = append(sr.unsure, w)
	}
	return err
}

// link records that draft id is GitHub comment remoteID. Callers hold prMu.
func (s *Session) link(id int64, remoteID string) {
	if i := slices.IndexFunc(s.pendingComments, func(d model.DraftCommentDTO) bool { return d.ID == id }); i >= 0 {
		s.pendingComments[i].RemoteID = remoteID
	}
}

func remoteByID(got []model.DraftCommentDTO) map[string]model.DraftCommentDTO {
	byID := make(map[string]model.DraftCommentDTO, len(got))
	for _, c := range got {
		byID[c.RemoteID] = c
	}
	return byID
}

// samePlace reports whether c, read from GitHub, is draft d as an add would have created it.
func samePlace(c, d model.DraftCommentDTO) bool {
	if c.Path != d.Path || c.Body != d.Body || c.ThreadID != d.ThreadID || c.Line != d.Line {
		return false
	}
	if d.ThreadID != "" || d.Line == 0 {
		return true
	}
	return c.Side == d.Side && c.StartLine == d.StartLine && (d.StartLine == 0 || c.StartSide == d.StartSide)
}
