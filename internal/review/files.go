package review

import (
	"fmt"
	"strings"
	"sync"

	"github.com/google/go-github/v93/github"

	"app/internal/ghapi"
	"app/internal/model"
)

// GetPRFiles returns the list of files changed in the currently loaded PR.
// Results are cached; the cache is cleared when LoadPR is called.
// Error prefix: "notfound:" if no PR has been loaded.
func (s *Session) GetPRFiles() ([]model.PRFileDTO, error) {
	if l := s.local.Load(); l != nil {
		return l.rows(s.ctx)
	}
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
	s.retryFailedSubmodules()
	result := make([]model.PRFileDTO, 0, len(s.prFilesCache))
	for _, f := range s.prFilesCache {
		result = append(result, s.prFileDTO(f))
	}
	return result, nil
}

// fileID identifies a file in the Files list by its PRFileDTO.Repo and path, and pointer for a submodule's
// pointer row, which a regular file can share both with when one replaces the other.
type fileID struct {
	repo, path string
	pointer    bool
}

// GetViewedFiles returns the files the user has marked as viewed on GitHub for the loaded PR,
// marks on submodule files included, and the submodules whose PR's marks couldn't be read.
// It is separate from GetPRFiles so the file list still loads when this lookup fails.
func (s *Session) GetViewedFiles() (model.ViewedFilesDTO, error) {
	if l := s.local.Load(); l != nil {
		return model.ViewedFilesDTO{Files: l.viewedKeys()}, nil
	}
	s.prMu.Lock()
	defer s.prMu.Unlock()
	if s.ghClient() == nil {
		return model.ViewedFilesDTO{}, fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return model.ViewedFilesDTO{}, fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	if err := s.loadPRFiles(); err != nil {
		return model.ViewedFilesDTO{}, err
	}
	if err := s.loadViewed(); err != nil {
		return model.ViewedFilesDTO{}, err
	}
	out := model.ViewedFilesDTO{Files: []model.FileKeyDTO{}}
	for _, f := range s.prFilesCache {
		if dto := s.prFileDTO(f); dto.Viewed {
			out.Files = append(out.Files, model.FileKeyDTO{Submodule: dto.Repo, Path: dto.Filename, Pointer: dto.Status == "submodule"})
		}
	}
	for p, sub := range s.prSubmodules {
		if sub.viewedUnknown {
			out.UnknownSubmodules = append(out.UnknownSubmodules, p)
		}
	}
	return out, nil
}

// loadViewed fills viewedFiles on first use, and otherwise reads again the marks of the submodule PRs
// whose read failed, once their backoff has passed.
func (s *Session) loadViewed() error {
	if s.viewedFiles != nil {
		for _, sub := range s.prSubmodules {
			if sub.viewedUnknown && sub.due() {
				s.fetchViewedOf(sub)
			}
		}
		return nil
	}
	viewed, err := ghapi.FetchViewedFiles(s.ctx, s.gitHubHTTP(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return err
	}
	s.viewedFiles = make(map[fileID]bool, len(viewed))
	for p, v := range viewed {
		s.viewedFiles[fileID{path: p}] = v
	}
	for _, sub := range s.prSubmodules {
		s.fetchViewedOf(sub)
	}
	return nil
}

// SetFileViewed marks or unmarks a file as viewed on GitHub, like the "Viewed" checkbox on github.com.
// submodule is the file's PRFileDTO.Repo and pointer is set for a pointer row; GitHub keeps one mark per path,
// so on the loaded PR's own files a pointer row and a regular file at its path share it. rerouted reports that the submodule's PR, checked again,
// changed whether it takes the mark or gitura keeps it, so that submodule's rows in GetPRFiles changed.
// Error prefix: "notfound:" — no such file in the loaded change.
func (s *Session) SetFileViewed(submodule, path string, pointer, viewed bool) (rerouted bool, err error) {
	if l := s.local.Load(); l != nil {
		return false, l.setViewed(fileID{submodule, path, pointer}, viewed)
	}
	s.prMu.Lock()
	defer s.prMu.Unlock()
	if s.ghClient() == nil {
		return false, fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return false, fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	if err := s.loadPRFiles(); err != nil {
		return false, err
	}
	if submodule != "" {
		sub, f, err := s.submoduleFile(fileID{submodule, path, pointer})
		if err != nil {
			return false, err
		}
		return s.setSubmoduleFileViewed(sub, f, viewed)
	}
	if err := ghapi.SetFileViewed(s.ctx, s.gitHubHTTP(), s.prCache.NodeID, path, viewed); err != nil {
		return false, err
	}
	if s.viewedFiles != nil {
		s.viewedFiles[fileID{path: path}] = viewed
	}
	return false, nil
}

// GetFileAtHead returns the text of a file at the loaded PR's head commit; for a file inside a
// bumped submodule (submodule set), at the commit the submodule is bumped to.
// Error prefix: "notfound:" if no PR is loaded or the file is not at the head commit.
func (s *Session) GetFileAtHead(submodule, path string) (string, error) {
	owner, repo, ref, path, err := s.headOf(submodule, path)
	if err != nil {
		return "", err
	}
	key := fileAt{s.ghClient(), owner, repo, ref, path}
	if content, ok := s.headFiles.get(key); ok {
		return content, nil
	}
	content, _, err := ghapi.FetchFileContent(s.ctx, s.ghClient(), owner, repo, path, ref)
	if err != nil {
		return "", err
	}
	s.headFiles.put(key, content)
	return content, nil
}

// fileAt names a file at a commit as client reads it; ref is always a commit SHA, so its content never changes.
// The client keeps one account's private files from another.
type fileAt struct {
	client                 *github.Client
	owner, repo, ref, path string
}

// fileCache holds GetFileAtHead's file contents; its zero value is empty and ready to use.
type fileCache struct {
	mu sync.Mutex
	m  map[fileAt]string
}

// fileCacheCap bounds fileCache, whose entries are whole files.
const fileCacheCap = 64

func (c *fileCache) get(k fileAt) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.m[k]
	return s, ok
}

func (c *fileCache) put(k fileAt, s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// ponytail: drops everything when full; an LRU if refetches after that show up.
	if c.m == nil || len(c.m) >= fileCacheCap {
		c.m = make(map[fileAt]string)
	}
	c.m[k] = s
}

// headOf returns the repository, commit and path that GetFileAtHead reads path from.
func (s *Session) headOf(submodule, path string) (owner, repo, ref, rel string, err error) {
	s.prMu.Lock()
	defer s.prMu.Unlock()
	if s.ghClient() == nil {
		return "", "", "", "", fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return "", "", "", "", fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	if err := s.loadPRFiles(); err != nil {
		return "", "", "", "", err
	}
	if submodule == "" {
		return s.prOwner, s.prRepo, s.prCache.HeadSHA, path, nil
	}
	sub := s.prSubmodules[submodule]
	switch {
	case sub == nil || !strings.HasPrefix(path, submodule+"/"):
		return "", "", "", "", fmt.Errorf("notfound: file %q is not in a submodule %s this pull request changes", path, submodule)
	case sub.to == "":
		return "", "", "", "", fmt.Errorf("notfound: file %q: its submodule is removed", path)
	}
	return sub.Owner, sub.Repo, sub.to, sub.rel(path), nil
}

// GetFileDiff fetches and parses the diff for a single file in the loaded PR; submodule is the file's
// PRFileDTO.Repo and pointer is set for a submodule's pointer row.
// Binary files return ParsedDiffDTO{IsBinary: true} with no hunks, no error.
// Error prefix: "notfound:" if no PR is loaded or the file is not in the diff.
func (s *Session) GetFileDiff(submodule, path string, pointer bool) (model.ParsedDiffDTO, error) {
	if l := s.local.Load(); l != nil {
		f, err := l.file(fileID{submodule, path, pointer})
		return f.Diff, err
	}
	s.prMu.Lock()
	defer s.prMu.Unlock()
	if s.ghClient() == nil {
		return model.ParsedDiffDTO{}, fmt.Errorf("auth: not authenticated")
	}
	if s.prCache == nil {
		return model.ParsedDiffDTO{}, fmt.Errorf("notfound: no PR loaded; call LoadPR first")
	}
	if err := s.loadPRFiles(); err != nil {
		return model.ParsedDiffDTO{}, err
	}
	f, err := s.prFile(fileID{submodule, path, pointer})
	if err != nil {
		return model.ParsedDiffDTO{}, err
	}
	return s.prFileDiff(f)
}

// prFile returns the listed file id names. Callers hold prMu.
func (s *Session) prFile(id fileID) (*github.CommitFile, error) {
	if id.repo != "" {
		_, f, err := s.submoduleFile(id)
		return f, err
	}
	for _, f := range s.prFilesCache {
		if s.prSubmoduleOf[f] == nil && s.idOf(nil, f) == id {
			return f, nil
		}
	}
	return nil, fmt.Errorf("notfound: file %q not in PR diff", id.path)
}

// submoduleFile returns the bump of submodule id.repo and its listed file id names. Callers hold prMu.
func (s *Session) submoduleFile(id fileID) (*prSubmodule, *github.CommitFile, error) {
	sub := s.prSubmodules[id.repo]
	if f := s.bumpFile(sub, id.path, id.pointer); f != nil {
		return sub, f, nil
	}
	return nil, nil, fmt.Errorf("notfound: file %q is not among the changes of a submodule %s this pull request bumps", id.path, id.repo)
}

// prFileDiff parses f's diff, first loading the content of a whole-tree submodule file still without it.
func (s *Session) prFileDiff(f *github.CommitFile) (model.ParsedDiffDTO, error) {
	if sub := s.prSubmoduleOf[f]; sub != nil && sub.TreeRef != "" && f.Patch == nil && f.GetChanges() == 0 {
		if err := ghapi.FillWholeFile(s.ctx, s.ghClient(), sub.Owner, sub.Repo, f.GetSHA(), f); err != nil {
			return model.ParsedDiffDTO{}, err
		}
	}
	return ghapi.ParseCommitFileDiff(f), nil
}
