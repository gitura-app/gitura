package review

import (
	"errors"
	"fmt"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
)

// errSuperseded is returned by a load that a later load of the same pull request or checkout overtook.
var errSuperseded = errors.New("conflict: a later load superseded this one")

// errNoLocal is returned by calls on the local checkout's Session while no checkout is open.
var errNoLocal = errors.New("notfound: no local review is open")

// errLocalGone refuses a call on a checkout that is no longer open.
var errLocalGone = errors.New("conflict: this checkout is no longer open")

// flight is a load under way; err is set before done is closed.
type flight struct {
	gen  int64
	done chan struct{}
	err  error
}

// takeOff registers a load that overtakes any under way. Callers hold loadingMu.
func (s *Session) takeOff() *flight {
	s.loading = &flight{gen: s.loadGen.Add(1), done: make(chan struct{})}
	return s.loading
}

// joinLoad returns the load to wait for: the one under way, or a new one that is the caller's to fly; nil once the
// pull request is loaded.
func (s *Session) joinLoad() (f *flight, mine bool) {
	s.loadingMu.Lock()
	defer s.loadingMu.Unlock()
	if s.summary() != nil {
		return nil, false
	}
	if s.loading != nil {
		return s.loading, false
	}
	return s.takeOff(), true
}

// ensureLoaded loads the pull request unless it is loaded. Calls that arrive together share one load. Callers must
// not hold prMu, which the load takes.
func (s *Session) ensureLoaded() error {
	if s.prNumber == 0 && s.summary() == nil {
		return errNoLocal
	}
	for {
		f, mine := s.joinLoad()
		if f == nil {
			return nil
		}
		if mine {
			_, _ = s.fly(f)
		}
		<-f.done
		if f.err != nil && !errors.Is(f.err, errSuperseded) {
			return f.err
		}
	}
}

// LoadPR fetches the pull request, its review threads, comments and reviews, and returns its summary with
// CommentCount and UnresolvedCount computed from the threads left after dropping ignored commenters'. Drafts of the
// pending review stay.
//
// Progress events ("pr:load-progress") are emitted during the paginated GraphQL fetch.
//
// Error prefixes: "auth:" — no client; "notfound:" — PR absent; "github:" — API error;
// "conflict:" — a later LoadPR started before this one finished, so this one changed nothing.
func (s *Session) LoadPR() (model.PullRequestSummary, error) {
	s.loadingMu.Lock()
	f := s.takeOff()
	s.loadingMu.Unlock()
	return s.fly(f)
}

// fly runs the load f and tells those waiting for it.
func (s *Session) fly(f *flight) (model.PullRequestSummary, error) {
	pr, err := s.load(f.gen)

	s.loadingMu.Lock()
	if s.loading == f {
		s.loading = nil
	}
	s.loadingMu.Unlock()
	f.err = err
	close(f.done)
	return pr, err
}

func (s *Session) load(gen int64) (model.PullRequestSummary, error) {
	if s.ghClient() == nil {
		return model.PullRequestSummary{}, fmt.Errorf("auth: not authenticated")
	}
	started := s.nextSeq()
	pr, err := ghapi.FetchPR(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		logger.L.Error("FetchPR failed", "err", err)
		return model.PullRequestSummary{}, err
	}
	talk, err := s.fetchConversation(func(loaded, total int) {
		s.emit("pr:load-progress", model.LoadProgress{Owner: s.prOwner, Repo: s.prRepo, Number: s.prNumber, Loaded: loaded, Total: total})
	})
	if err != nil {
		return model.PullRequestSummary{}, err
	}
	pr.Owner, pr.Repo = s.prOwner, s.prRepo

	s.prMu.Lock()
	defer s.prMu.Unlock()
	if s.loadGen.Load() != gen {
		return model.PullRequestSummary{}, errSuperseded
	}
	s.prFilesCache, s.prSubmodules, s.prSubmoduleOf = nil, nil, nil
	s.viewedFiles = nil

	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	s.keepConversation(talk, started)
	pr.CommentCount, pr.UnresolvedCount = len(s.threads), countUnresolved(s.threads)
	if s.prCache != nil && started < s.bodyAt {
		pr.Body = s.prCache.Body
	}
	s.prCache = pr
	s.commits = nil
	logger.L.Info("LoadPR complete", "pr", s.ID().String(), "threads", pr.CommentCount, "unresolved", pr.UnresolvedCount)
	return *pr, nil
}

// Describe fetches the pull request as it is on GitHub now, without moving the head loaded here: what the user has on
// screen, and may merge or approve, stays what they looked at.
// Error prefixes: "auth:" — no client; "notfound:" — PR absent; "github:" — API error.
func (s *Session) Describe() (model.PullRequestSummary, error) {
	if s.ghClient() == nil {
		return model.PullRequestSummary{}, fmt.Errorf("auth: not authenticated")
	}
	pr, err := ghapi.FetchPR(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return model.PullRequestSummary{}, err
	}
	return *pr, nil
}

// conversation is a pull request's review threads, general comments and reviews, without ignored commenters'.
type conversation struct {
	threads  []model.CommentThreadDTO
	comments []model.IssueCommentDTO
	reviews  []model.ReviewDTO
}

func (s *Session) fetchConversation(progress func(loaded, total int)) (conversation, error) {
	threads, err := ghapi.FetchReviewThreads(s.ctx, s.gitHubHTTP(), s.prOwner, s.prRepo, s.prNumber, progress)
	if err != nil {
		return conversation{}, err
	}
	comments, err := ghapi.FetchIssueComments(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return conversation{}, err
	}
	reviews, err := ghapi.FetchReviews(s.ctx, s.api(), s.prOwner, s.prRepo, s.prNumber)
	if err != nil {
		return conversation{}, err
	}
	ignored := s.ignoredLogins()
	return conversation{
		threads:  filterIgnoredThreads(threads, ignored),
		comments: filterIgnoredIssueComments(comments, ignored),
		reviews:  filterIgnoredReviews(reviews, ignored),
	}, nil
}

func (s *Session) nextSeq() int64 {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	s.dataSeq++
	return s.dataSeq
}

// keepConversation stores talk, fetched since started, unless a later fetch or a change was stored meanwhile, and
// reports whether it did. Callers hold dataMu.
func (s *Session) keepConversation(talk conversation, started int64) bool {
	if started < s.dataAt {
		return false
	}
	s.dataAt = started
	s.threads, s.issueComments = talk.threads, talk.comments
	s.reviews = ghapi.DecorateReviewsWithThreadStatus(talk.reviews, talk.threads)
	return true
}

// editData runs fn, a change to the conversation, under dataMu, so a fetch that started before it doesn't undo it.
func (s *Session) editData(fn func()) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	s.dataSeq++
	s.dataAt = s.dataSeq
	fn()
}

// cloneThreads copies threads deep enough that a later change to the session's leaves the copy alone.
func cloneThreads(threads []model.CommentThreadDTO) []model.CommentThreadDTO {
	out := make([]model.CommentThreadDTO, len(threads))
	for i, t := range threads {
		t.Comments = append([]model.ReviewCommentDTO{}, t.Comments...)
		out[i] = t
	}
	return out
}
