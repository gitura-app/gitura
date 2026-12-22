package review

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/logger"
)

// prSubmodule is one submodule pointer the loaded PR moves.
type prSubmodule struct {
	ghapi.SubmoduleChanges
	path, from, to, rng string
	// in is the submodule whose bump moves this one inside it, nil for one the loaded PR bumps itself.
	in *prSubmodule
	// failed is set when loading the files failed, so GetPRFiles retries.
	failed bool
	// pr is the submodule's open PR whose head is to, nil when there is none; prFiles are its files by relative
	// path, a pointer and the file replacing it sharing one.
	pr      *github.PullRequest
	prFiles map[string][]*github.CommitFile
	// prUnknown is set while looking up pr has failed, as opposed to finding none.
	prUnknown bool
	// checkedAt is when pr was last found to be open at to, or found missing.
	checkedAt time.Time
	// viewedUnknown is set while reading the viewed marks on pr has failed.
	viewedUnknown bool
	// retryAt is when a failed load or lookup may be tried again; failures counts them, setting the delay.
	retryAt  time.Time
	failures int
}

// submoduleRetryDelay is the first wait before retrying a failed submodule load, which runs under prMu; it
// doubles with each failure up to submoduleMaxRetryDelay.
const (
	submoduleRetryDelay    = 30 * time.Second
	submoduleMaxRetryDelay = 10 * time.Minute
)

// submodulePRMaxAge is how long a viewed mark or routing trusts that a submodule's PR is still open at the
// bump, or still missing.
const submodulePRMaxAge = time.Minute

// backOff puts off retrying s after failure err, until a rate limit err reports has reset if later.
func (s *prSubmodule) backOff(err error) {
	delay := min(submoduleRetryDelay<<min(s.failures, 5), submoduleMaxRetryDelay)
	s.failures++
	s.retryAt = time.Now().Add(delay)
	if reset := rateLimitReset(err); reset.After(s.retryAt) {
		s.retryAt = reset
	}
}

// rateLimitReset is when the rate limit err hit lifts, zero when err is no rate limit.
func rateLimitReset(err error) time.Time {
	var rl *github.RateLimitError
	var abuse *github.AbuseRateLimitError
	switch {
	case errors.As(err, &rl):
		return rl.Rate.Reset.Time
	case errors.As(err, &abuse):
		return time.Now().Add(abuse.GetRetryAfter())
	}
	return time.Time{}
}

func (s *prSubmodule) due() bool {
	return !time.Now().Before(s.retryAt)
}

// staleNoPR reports whether s's PR was found missing over submodulePRMaxAge ago: one may have opened since.
func (s *prSubmodule) staleNoPR() bool {
	return s.pr == nil && !s.prUnknown && !s.failed && s.to != "" && len(s.Files) > 0 && time.Since(s.checkedAt) > submodulePRMaxAge
}

// bump is s's "old..new" commits, "" when s is nil.
func (s *prSubmodule) bump() string {
	if s == nil {
		return ""
	}
	return s.from + ".." + s.to
}

// rel is path relative to s's repository; with s nil, the loaded PR's.
func (s *prSubmodule) rel(path string) string {
	if s == nil {
		return path
	}
	return strings.TrimPrefix(path, s.path+"/")
}

// prFileLike returns the submodule PR's file at bf's path that, like bf, a file of s's bump, reads as a pointer
// change or not, nil when the PR lists none.
func (s *prSubmodule) prFileLike(bf *github.CommitFile) *github.CommitFile {
	if s.pr == nil || bf == nil {
		return nil
	}
	_, _, pointer := ghapi.SubmoduleBump(bf)
	for _, f := range s.prFiles[s.rel(bf.GetFilename())] {
		if _, _, bump := ghapi.SubmoduleBump(f); bump == pointer {
			return f
		}
	}
	return nil
}

// bumpFile returns the file at path in sub's bump, its pointer row when pointer is set: a submodule replaced by a
// file at its path lists both. nil when sub is nil or its bump changes no such file. Callers hold prMu.
func (s *Session) bumpFile(sub *prSubmodule, path string, pointer bool) *github.CommitFile {
	if sub == nil {
		return nil
	}
	for _, f := range sub.Files {
		if f.GetFilename() == path && isPointerRow(s.prSubmodules[path], sub, f) == pointer {
			return f
		}
	}
	return nil
}

// isPointerRow reports whether f, listed in submodule in (nil for the loaded PR), is the pointer row of bump s.
func isPointerRow(s, in *prSubmodule, f *github.CommitFile) bool {
	if s == nil || s.in != in {
		return false
	}
	_, _, ok := ghapi.SubmoduleBump(f)
	return ok
}

// pointerOf returns the bump whose pointer row f is, nil for any other file. Callers hold prMu.
func (s *Session) pointerOf(f *github.CommitFile) *prSubmodule {
	if sub := s.prSubmodules[f.GetFilename()]; isPointerRow(sub, s.prSubmoduleOf[f], f) {
		return sub
	}
	return nil
}

// idOf is the fileID of f, listed in submodule in (nil for the loaded PR). Callers hold prMu.
func (s *Session) idOf(in *prSubmodule, f *github.CommitFile) fileID {
	id := fileID{path: f.GetFilename(), pointer: isPointerRow(s.prSubmodules[f.GetFilename()], in, f)}
	if in != nil {
		id.repo = in.path
	}
	return id
}

// loadPRFiles fills prFilesCache, adding the files changed inside each bumped submodule after its pointer.
// Callers hold prMu.
func (s *Session) loadPRFiles() error {
	if s.prFilesCache != nil {
		return nil
	}
	raw, err := ghapi.FetchPRFilesRaw(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return err
	}
	subs := map[string]*prSubmodule{}
	for _, sub := range s.loadBumps(nil, raw) {
		subs[sub.path] = sub
	}
	files, subOf := assemblePRFiles(raw, subs)
	s.prFilesCache, s.prSubmodules, s.prSubmoduleOf = files, subs, subOf
	s.prFilesTruncated = len(raw) >= prFileListCap
	s.loadSubViewed()
	for _, sub := range subs {
		s.migrateSubViewed(sub)
	}
	return nil
}

// prFileListCap is the most files GitHub's PR files list returns; it drops the rest without saying so.
const prFileListCap = 3000

// maxSubmoduleDepth is how many levels of submodules inside submodules PR mode expands.
const maxSubmoduleDepth = 3

// loadBumps loads each submodule bump among files, those of in (nil for the loaded PR's own), then the bumps
// inside each in turn.
// shortcut: a bump nested deeper than maxSubmoduleDepth shows as its pointer change only; raise the limit if needed.
func (s *Session) loadBumps(in *prSubmodule, files []*github.CommitFile) []*prSubmodule {
	if in.depth() >= maxSubmoduleDepth {
		return nil
	}
	var out []*prSubmodule
	for _, f := range files {
		if from, to, ok := ghapi.SubmoduleBump(f); ok {
			if sub := s.loadSubmodule(in, f.GetFilename(), from, to); sub != nil {
				out = append(append(out, sub), s.loadBumps(sub, sub.Files)...)
			}
		}
	}
	return out
}

// depth is how many submodules deep s sits, 1 for one the loaded PR bumps itself and 0 for nil.
func (s *prSubmodule) depth() int {
	n := 0
	for ; s != nil; s = s.in {
		n++
	}
	return n
}

// assemblePRFiles lists the parent PR's files with each submodule's files after its pointer row, nested ones
// likewise, and maps each submodule file to its bump. A submodule file may share its path with a parent file,
// as when a PR turns a tracked directory into a submodule: both are listed.
func assemblePRFiles(parent []*github.CommitFile, subs map[string]*prSubmodule) ([]*github.CommitFile, map[*github.CommitFile]*prSubmodule) {
	files := make([]*github.CommitFile, 0, len(parent))
	subOf := map[*github.CommitFile]*prSubmodule{}
	var add func(in *prSubmodule, fs []*github.CommitFile)
	add = func(in *prSubmodule, fs []*github.CommitFile) {
		for _, f := range fs {
			files = append(files, f)
			if in != nil {
				subOf[f] = in
			}
			if s := subs[f.GetFilename()]; isPointerRow(s, in, f) {
				add(s, s.Files)
			}
		}
	}
	add(nil, parent)
	return files, subOf
}

// retryFailedSubmodules loads again the submodules whose files failed to load, looks up again the PRs
// of those whose lookup failed, and reads again the viewed marks that failed to read, each once its backoff
// has passed.
func (s *Session) retryFailedSubmodules() {
	var retried []*prSubmodule
	for _, sub := range s.prSubmodules {
		switch {
		case !sub.due():
		case sub.failed:
			retried = append(retried, s.reloadSubmodule(sub)...)
		case sub.prUnknown:
			s.retrySubmodulePR(sub)
		case sub.viewedUnknown:
			s.addSubmoduleViewed(sub)
		}
	}
	if len(retried) == 0 {
		return
	}
	parent := slices.DeleteFunc(slices.Clone(s.prFilesCache), func(f *github.CommitFile) bool { return s.prSubmoduleOf[f] != nil })
	s.prFilesCache, s.prSubmoduleOf = assemblePRFiles(parent, s.prSubmodules)
	for _, sub := range retried {
		s.addSubmoduleViewed(sub)
	}
	s.loadSubViewed()
	for _, sub := range retried {
		s.migrateSubViewed(sub)
	}
}

// reloadSubmodule loads failed bump sub again, with the bumps inside it, and returns them all.
func (s *Session) reloadSubmodule(sub *prSubmodule) []*prSubmodule {
	path := sub.path
	if sub = s.fillSubmodule(&prSubmodule{in: sub.in, path: path, from: sub.from, to: sub.to, rng: sub.rng, failures: sub.failures}); sub == nil {
		delete(s.prSubmodules, path)
		return nil
	}
	loaded := append([]*prSubmodule{sub}, s.loadBumps(sub, sub.Files)...)
	for _, n := range loaded {
		s.prSubmodules[n.path] = n
	}
	return loaded
}

// retrySubmodulePR looks up sub's PR again after a failed lookup, then loads its viewed marks and moves there
// those kept in the app.
func (s *Session) retrySubmodulePR(sub *prSubmodule) {
	s.findSubmodulePR(sub)
	s.addSubmoduleViewed(sub)
	s.migrateSubViewed(sub)
}

// loadSubmodule fetches what a bump changes, inside submodule in or the loaded PR when nil, and the
// submodule's open PR at the new commit. Failures leave the pointer row in place with the files or PR missing.
// nil when path holds no submodule, only a file whose patch reads like a pointer change.
func (s *Session) loadSubmodule(in *prSubmodule, path, from, to string) *prSubmodule {
	return s.fillSubmodule(&prSubmodule{in: in, path: path, from: from, to: to, rng: shortSHA(from) + ".." + shortSHA(to)})
}

// fillSubmodule loads into sub what its bump changes and its PR, as loadSubmodule does.
func (s *Session) fillSubmodule(sub *prSubmodule) *prSubmodule {
	var err error
	sub.SubmoduleChanges, err = s.submoduleChanges(sub)
	if errors.Is(err, ghapi.ErrNotSubmodule) {
		return nil
	}
	if err == nil && sub.in != nil {
		sub.MoveUnder(sub.in.path)
	}
	if err != nil {
		logger.L.Warn("submodule files unavailable", "path", sub.path, "err", err)
		sub.failed = true
		sub.backOff(err)
		sub.Unavailable = cmp.Or(sub.Unavailable, "failed to load")
		return sub
	}
	sub.failures = 0
	if len(sub.Files) > 0 && sub.to != "" {
		s.findSubmodulePR(sub)
	}
	return sub
}

// submoduleChanges fetches what sub's bump changes, or copies an earlier fetch of the same bump.
func (s *Session) submoduleChanges(sub *prSubmodule) (ghapi.SubmoduleChanges, error) {
	owner, repo, ref, err := s.holderRef(sub)
	if err != nil {
		return ghapi.SubmoduleChanges{}, err
	}
	key := subChangesKey{owner, repo, ref, sub.in.rel(sub.path), sub.from, sub.to}
	if ch, ok := s.caches.subChanges.get(s.api(), key); ok {
		return ch, nil
	}
	ch, err := ghapi.FetchSubmoduleChanges(s.ctx, s.api(), owner, repo, ref, key.path, sub.from, sub.to)
	// Access may be granted later.
	if err == nil && ch.Unavailable != "no access" {
		s.caches.subChanges.put(s.api(), key, ch)
	}
	return ch, err
}

// subChangesKey is a bump of the submodule at path in owner/repo, whose .gitmodules at ref names the submodule's repository.
type subChangesKey struct{ owner, repo, ref, path, from, to string }

// subChangesCap bounds subChangesCache.
const subChangesCap = 128

// subChangesCache holds the bumps client fetched; commits never change, so neither does what a bump changes.
type subChangesCache struct {
	mu sync.Mutex
	// client is who fetched them: another account may lack access to the repositories.
	client *github.Client
	m      map[subChangesKey]ghapi.SubmoduleChanges
}

func (c *subChangesCache) get(client *github.Client, k subChangesKey) (ghapi.SubmoduleChanges, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.m[k]
	if !ok || c.client != client {
		return ghapi.SubmoduleChanges{}, false
	}
	return cloneChanges(ch), true
}

func (c *subChangesCache) put(client *github.Client, k subChangesKey, ch ghapi.SubmoduleChanges) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// ponytail: empties when full rather than evicting the oldest; LRU if reviews span that many bumps.
	if c.client != client || len(c.m) >= subChangesCap {
		c.client, c.m = client, map[subChangesKey]ghapi.SubmoduleChanges{}
	}
	c.m[k] = cloneChanges(ch)
}

// cloneChanges copies ch deep enough that renaming or filling in its files leaves the original alone.
func cloneChanges(ch ghapi.SubmoduleChanges) ghapi.SubmoduleChanges {
	files := make([]*github.CommitFile, len(ch.Files))
	for i, f := range ch.Files {
		cp := *f
		files[i] = &cp
	}
	ch.Files = files
	ch.OldSHAs, ch.Modes = maps.Clone(ch.OldSHAs), maps.Clone(ch.Modes)
	return ch
}

// holderRef is the repository holding sub and a commit of it where sub exists: for a nested submodule the one
// holding it is bumped to, or bumped from when sub is removed there.
func (s *Session) holderRef(sub *prSubmodule) (owner, repo, ref string, err error) {
	if sub.in == nil {
		ref, err = s.submoduleRef(sub.to)
		return s.prOwner, s.prRepo, ref, err
	}
	ref = sub.in.to
	if sub.to == "" {
		ref = sub.in.from
	}
	return sub.in.Owner, sub.in.Repo, ref, nil
}

// submoduleRef is a parent commit holding a submodule bumped to to: the PR head, or for a removed
// submodule (to "") the merge base the PR's diff starts from.
func (s *Session) submoduleRef(to string) (string, error) {
	if to != "" {
		return s.prCache.HeadSHA, nil
	}
	c, _, err := s.api().Repositories.CompareCommits(s.ctx, s.prOwner, s.prRepo, s.prCache.BaseBranch, s.prCache.HeadSHA, &github.ListOptions{PerPage: 1})
	if err != nil {
		return "", fmt.Errorf("github: get PR merge base: %w", err)
	}
	return c.GetMergeBaseCommit().GetSHA(), nil
}

// findSubmodulePR looks up sub's open PR at its new commit and that PR's files, setting prUnknown when either fails.
func (s *Session) findSubmodulePR(sub *prSubmodule) {
	pr, err := ghapi.FindOpenPRForCommit(s.ctx, s.api(), sub.Owner, sub.Repo, sub.to)
	if err != nil {
		logger.L.Warn("submodule PR lookup failed", "path", sub.path, "err", err)
		sub.prUnknown = true
		sub.backOff(err)
		return
	}
	sub.prUnknown, sub.checkedAt = false, time.Now()
	sub.pr, sub.prFiles = nil, nil
	if pr == nil {
		sub.failures = 0
		return
	}
	prFiles, err := ghapi.FetchPRFilesRaw(s.ctx, s.api(), sub.Owner, sub.Repo, pr.GetNumber())
	if err != nil {
		// Without its files the PR can take neither comments nor viewed marks.
		logger.L.Warn("submodule PR files unavailable", "path", sub.path, "err", err)
		sub.prUnknown = true
		sub.backOff(err)
		return
	}
	sub.failures = 0
	sub.setPR(pr, prFiles)
}

func (s *prSubmodule) setPR(pr *github.PullRequest, files []*github.CommitFile) {
	s.pr, s.prFiles = pr, make(map[string][]*github.CommitFile, len(files))
	for _, f := range files {
		s.prFiles[f.GetFilename()] = append(s.prFiles[f.GetFilename()], f)
	}
}

// revalidateSubmodulePR reads sub's PR again and drops it from sub when it is closed or its head is no longer
// the bumped commit, so its drafts fold and its viewed marks stay in the app; it reports whether it dropped it.
// A PR retargeted to another base keeps its head but not its diff, so its files are read again, as they are
// when refetch is set, and its viewed marks with them.
func (s *Session) revalidateSubmodulePR(sub *prSubmodule, refetch bool) (bool, error) {
	pr, _, err := s.api().PullRequests.Get(s.ctx, sub.Owner, sub.Repo, sub.pr.GetNumber())
	if err != nil {
		return false, fmt.Errorf("github: check %s is still open: %w", sub.prName(), err)
	}
	if pr.GetState() != "open" || pr.GetHead().GetSHA() != sub.to {
		logger.L.Info("submodule PR no longer takes comments", "pr", sub.prName(), "state", pr.GetState())
		sub.pr, sub.prFiles, sub.checkedAt, sub.viewedUnknown = nil, nil, time.Now(), false
		return true, nil
	}
	if refetch || pr.GetBase().GetSHA() != sub.pr.GetBase().GetSHA() {
		files, err := ghapi.FetchPRFilesRaw(s.ctx, s.api(), sub.Owner, sub.Repo, pr.GetNumber())
		if err != nil {
			return false, fmt.Errorf("github: read the files of %s again: %w", sub.prName(), err)
		}
		logger.L.Info("submodule PR files read again", "pr", sub.prName(), "base", pr.GetBase().GetSHA())
		sub.setPR(pr, files)
		s.addSubmoduleViewed(sub)
		s.migrateSubViewed(sub)
	}
	sub.checkedAt = time.Now()
	return false, nil
}

// prName is s's open PR as "owner/repo#12", "" when there is none or s is nil.
func (s *prSubmodule) prName() string {
	if s == nil || s.pr == nil {
		return ""
	}
	return fmt.Sprintf("%s/%s#%d", s.Owner, s.Repo, s.pr.GetNumber())
}

func shortSHA(sha string) string {
	if sha == "" {
		return "0000000"
	}
	return sha[:min(7, len(sha))]
}
