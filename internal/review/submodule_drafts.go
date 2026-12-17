package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// toSubmodulePR reports whether d can go to sub's PR as a review comment: it is on a file in that
// PR's diff, on lines inside its hunks. Other drafts on submodule files are folded into the parent's.
// Callers hold prMu.
func (s *Session) toSubmodulePR(sub *prSubmodule, d model.DraftCommentDTO) bool {
	bf := s.bumpFile(sub, d.Path, d.Pointer)
	pf := sub.prFileLike(bf)
	if pf == nil {
		return false
	}
	if d.Line == 0 {
		return true
	}
	// Both diffs end at the PR head, so right-side lines agree; left-side ones only if the base does too.
	sameBase := bf.GetPatch() == pf.GetPatch()
	if !sameBase && (d.Side == "LEFT" || (d.StartLine > 0 && d.StartSide == "LEFT")) {
		return false
	}
	return draftInHunks(d, ghapi.ParseCommitFileDiff(pf).Hunks)
}

// draftInHunks reports whether d's line, and start line if any, sit in one hunk of hunks.
func draftInHunks(d model.DraftCommentDTO, hunks []model.DiffHunkDTO) bool {
	start, startSide := d.Line, d.Side
	if d.StartLine > 0 {
		start, startSide = d.StartLine, d.StartSide
	}
	return slices.ContainsFunc(hunks, func(h model.DiffHunkDTO) bool {
		return hunkHas(h, startSide, start) && hunkHas(h, d.Side, d.Line)
	})
}

func hunkHas(h model.DiffHunkDTO, side string, line int) bool {
	if side == "LEFT" {
		return line >= h.OldStart && line < h.OldStart+h.OldLines
	}
	return line >= h.NewStart && line < h.NewStart+h.NewLines
}

// foldComments renders submodule drafts as a review-body section, one bullet per draft, each naming its
// submodule: two repositories can hold a file at one path.
func foldComments(drafts []model.DraftCommentDTO) string {
	var b strings.Builder
	b.WriteString("**Comments on submodule files**\n")
	for _, d := range drafts {
		where := "file"
		switch {
		case d.Line > 0 && d.StartLine > 0 && d.StartLine != d.Line:
			where = fmt.Sprintf("L%d–%d", d.StartLine, d.Line)
		case d.Line > 0:
			where = fmt.Sprintf("L%d", d.Line)
		}
		if d.Line > 0 && d.Side == "LEFT" {
			where += " (old)"
		}
		repo := "submodule " + d.Submodule
		if d.Pointer {
			repo = "pointer, in submodule " + d.Submodule
		}
		// Indenting continuation lines keeps a multi-line body inside its bullet.
		fmt.Fprintf(&b, "\n- `%s` (%s) %s — %s", d.Path, repo, where, strings.ReplaceAll(d.Body, "\n", "\n  "))
	}
	return b.String()
}

// withFolded appends the section for folded to body.
func withFolded(body string, folded []model.DraftCommentDTO) string {
	if len(folded) == 0 {
		return body
	}
	if body == "" {
		return foldComments(folded)
	}
	return body + "\n\n" + foldComments(folded)
}

var reviewVerdicts = []string{"COMMENT", "APPROVE", "REQUEST_CHANGES"}

// checkSubmoduleChoices rejects a choice for a path the loaded PR doesn't bump, with an unknown mode or
// verdict, or with a verdict GitHub refuses on the viewer's own PR.
func (s *Session) checkSubmoduleChoices(choices []model.SubmoduleReviewChoice) error {
	for _, c := range choices {
		if err := s.checkSubmoduleChoice(c); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) checkSubmoduleChoice(c model.SubmoduleReviewChoice) error {
	switch {
	case s.prSubmodules[c.Path] == nil && !s.hasSubmoduleDrafts(c.Path):
		return fmt.Errorf("validation: %q is not a submodule this pull request changes", c.Path)
	case c.Mode == "fold" || c.Mode == "comments":
	case c.Mode != "review":
		return fmt.Errorf("validation: unknown mode %q for submodule %s", c.Mode, c.Path)
	case s.prSubmodules[c.Path].prName() == "":
		return fmt.Errorf("validation: submodule %s has no open pull request to review", c.Path)
	case !slices.Contains(reviewVerdicts, c.Verdict):
		return fmt.Errorf("validation: unknown verdict %q for submodule %s", c.Verdict, c.Path)
	case c.Verdict != "COMMENT":
		return s.checkNotOwnPR(s.prSubmodules[c.Path])
	}
	return nil
}

// hasSubmoduleDrafts reports whether drafts are pending on files of the submodule at path, which a bump since
// dropped from the PR may leave.
func (s *Session) hasSubmoduleDrafts(path string) bool {
	return slices.ContainsFunc(s.pendingComments, func(d model.DraftCommentDTO) bool { return d.Submodule == path })
}

// checkNotOwnPR rejects an Approve or Request changes verdict on sub's PR when the viewer wrote it.
func (s *Session) checkNotOwnPR(sub *prSubmodule) error {
	own, err := s.ownSubmodulePR(sub)
	if err != nil {
		return err
	}
	if own {
		return fmt.Errorf("validation: %s is your own pull request; GitHub lets you only comment on it", sub.prName())
	}
	return nil
}

// ownSubmodulePR reports whether the viewer wrote sub's open PR.
func (s *Session) ownSubmodulePR(sub *prSubmodule) (bool, error) {
	if sub.pr == nil {
		return false, nil
	}
	login, err := s.viewerLogin()
	if err != nil {
		return false, err
	}
	return sub.pr.GetUser().GetLogin() == login, nil
}

// choiceFor returns the choice for the submodule at path; without one its drafts fold into the review body.
func choiceFor(choices []model.SubmoduleReviewChoice, path string) model.SubmoduleReviewChoice {
	for _, c := range choices {
		if c.Path == path {
			return c
		}
	}
	return model.SubmoduleReviewChoice{Path: path, Mode: "fold"}
}

// outdatedDrafts counts the pending drafts on the submodule at path written against another bump than sub,
// the one loaded now (nil when the PR no longer bumps it).
func (s *Session) outdatedDrafts(path string, sub *prSubmodule) int {
	n := 0
	for _, d := range s.pendingComments {
		if d.Submodule == path && d.Bump != sub.bump() {
			n++
		}
	}
	return n
}

// canGoToSubmodulePR reports whether d can go to its submodule's PR. The submodule is the one d was
// written in: a bump since dropped from the PR or changed leaves its drafts to fold. A parent head move that
// keeps the bump keeps d's lines, which come from the bump's diff.
func (s *Session) canGoToSubmodulePR(d model.DraftCommentDTO) bool {
	sub := s.prSubmodules[d.Submodule]
	return sub != nil && d.Bump == sub.bump() && s.toSubmodulePR(sub, d)
}

// SubmoduleDrafts says, for each submodule with pending drafts on its files, how many of them can
// go to its open PR and how many SubmitReview adds to the review body regardless. A failed lookup
// of the submodule's PR is retried first, at most once per submoduleRetryDelay unless retry is set, and
// one that found none is repeated past submodulePRMaxAge.
// Error prefix: "auth:" — no client; "notfound:" — no PR loaded; "github:" — API error.
func (s *Session) SubmoduleDrafts(retry bool) ([]model.SubmoduleDraftsDTO, error) {
	s.prMu.Lock()
	defer s.prMu.Unlock()
	if s.ghClient() == nil {
		return nil, fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return nil, fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	if err := s.loadPRFiles(); err != nil {
		return nil, err
	}
	out := []model.SubmoduleDraftsDTO{}
	for _, d := range s.pendingComments {
		if d.Submodule == "" || slices.ContainsFunc(out, func(o model.SubmoduleDraftsDTO) bool { return o.Path == d.Submodule }) {
			continue
		}
		entry, err := s.submoduleDraftsEntry(d.Submodule, retry)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	routes := s.draftRoutes()
	for i := range out {
		r := routes[out[i].Path]
		out[i].ToPR, out[i].Folded = r.toPR, r.folded
	}
	return out, nil
}

// route is where a submodule's pending drafts go: how many to its PR, if any, and how many into the review body.
type route struct {
	pr           string
	toPR, folded int
}

// draftRoutes is the route of each submodule with pending drafts, by path.
func (s *Session) draftRoutes() map[string]route {
	routes := map[string]route{}
	for _, d := range s.pendingComments {
		if d.Submodule == "" {
			continue
		}
		r := routes[d.Submodule]
		r.pr = s.prSubmodules[d.Submodule].prName()
		if s.canGoToSubmodulePR(d) {
			r.toPR++
		} else {
			r.folded++
		}
		routes[d.Submodule] = r
	}
	return routes
}

// checkRouting rejects choices made on other routes than the drafts' now, as SubmoduleDrafts showed them.
func (s *Session) checkRouting(choices []model.SubmoduleReviewChoice) error {
	shown := map[string]route{}
	for _, c := range choices {
		shown[c.Path] = route{c.PR, c.ToPR, c.Folded}
	}
	if !maps.Equal(shown, s.draftRoutes()) {
		return fmt.Errorf("conflict: where the comments on submodule files go changed since you looked; nothing was sent, check them and submit again")
	}
	return nil
}

// submoduleDraftsEntry is the SubmoduleDrafts entry for the submodule at path, without counts.
func (s *Session) submoduleDraftsEntry(path string, retry bool) (model.SubmoduleDraftsDTO, error) {
	sub := s.prSubmodules[path]
	if sub == nil {
		return model.SubmoduleDraftsDTO{Path: path, Outdated: s.outdatedDrafts(path, nil)}, nil
	}
	rerouted := false
	if (sub.prUnknown && (retry || sub.due())) || sub.staleNoPR() {
		s.retrySubmodulePR(sub)
	} else {
		rerouted = s.recheckFoldingPR(sub)
	}
	own, err := s.ownSubmodulePR(sub)
	if err != nil {
		return model.SubmoduleDraftsDTO{}, err
	}
	u := s.frozenModes()[path]
	entry := model.SubmoduleDraftsDTO{Path: path, PR: sub.prName(), PRURL: sub.pr.GetHTMLURL(), OwnPR: own, PRUnknown: sub.prUnknown, InFlightReview: u.inFlight(), Outdated: s.outdatedDrafts(path, sub), Rerouted: rerouted}
	if u != nil {
		entry.InFlight = u.mode()
	}
	return entry, nil
}

// recheckFoldingPR reads sub's PR again past submodulePRMaxAge when none of its drafts can go there: a retarget
// may have brought their lines into its diff, and submit rechecks only the PRs drafts go to. A failed read
// leaves them folding. It reports whether the read moved viewed marks, as recheckViewedRoute does.
func (s *Session) recheckFoldingPR(sub *prSubmodule) bool {
	if sub.pr == nil || time.Since(sub.checkedAt) <= submodulePRMaxAge || s.draftRoutes()[sub.path].toPR > 0 {
		return false
	}
	rerouted, err := s.rerouted(sub, func() error {
		_, err := s.revalidateSubmodulePR(sub, false)
		return err
	})
	if err != nil {
		logger.L.Warn("submodule PR recheck failed", "path", sub.path, "err", err)
	}
	return rerouted
}
