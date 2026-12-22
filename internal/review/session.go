// Package review is the review engine behind one user's workspace: a Session per pull request, and one for the
// local checkout, each with its files, threads and viewed marks, and the pending review with its submodule routing.
package review

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/go-github/v93/github"

	"app/internal/model"
)

// Deps is what a Session takes from the workspace that holds it.
type Deps struct {
	// Ctx carries the Laravel application, whose database keeps viewed marks on submodule files, and lasts as
	// long as the session.
	Ctx context.Context
	// User owns those marks; 0 when there is no database to keep them in.
	User int64
	// Client returns the GitHub client, nil until signed in; signing in replaces it.
	Client func() *github.Client
	// HTTP returns a client for GitHub's GraphQL and raw REST calls, authenticated as Client's.
	HTTP func() *http.Client
	// Login returns the signed-in user's login.
	Login func() (string, error)
	// Ignored returns the logins whose comments the user hides.
	Ignored func() map[string]struct{}
	// Emit sends a named event to the frontend.
	Emit func(name string, data ...any)
	// Changed, when set, is told of each change a Session makes to a pull request on GitHub.
	Changed func(pr model.PRID)
}

// Session is the review engine of one pull request, or of the local checkout, and the pending review on it. A pull
// request's Session never moves to another one, and loads it from GitHub on the first call that needs it.
type Session struct {
	ctx  context.Context
	user int64

	ghClient      func() *github.Client
	gitHubHTTP    func() *http.Client
	viewerLogin   func() (string, error)
	ignoredLogins func() map[string]struct{}
	emit          func(name string, data ...any)
	onChange      func(model.PRID)

	// retired is set once the account the Session was opened for signed out: a submit still running must not go on as
	// the next one.
	retired atomic.Bool

	// prOwner, prRepo and prNumber name the pull request, for good; prNumber is 0 for the local checkout's Session.
	prOwner  string
	prRepo   string
	prNumber int

	// dataMu guards the fields down to commits, and is never held during a request, so reading the conversation
	// doesn't wait for a submit. Writing prCache takes prMu as well, so either lock is enough to read it.
	dataMu sync.Mutex
	// prCache is nil until LoadPR; it is replaced, never changed in place.
	prCache       *model.PullRequestSummary
	threads       []model.CommentThreadDTO
	issueComments []model.IssueCommentDTO
	reviews       []model.ReviewDTO
	// commits is filled lazily by GetPRTimeline; cleared on LoadPR.
	commits []model.CommitDTO
	// dataSeq numbers fetches of the conversation and changes made to it, and dataAt is the latest one stored, so a
	// fetch that started before a change or a later fetch doesn't undo it.
	dataSeq, dataAt int64
	// bodyAt is dataSeq at the last edit made here to the description.
	bodyAt int64

	// loadingMu guards loading, the load ensureLoaded waits for instead of starting its own.
	loadingMu sync.Mutex
	loading   *flight

	// prMu guards the file state below from prFilesCache to subViewed and the files it holds, and the pending
	// review state; calls run concurrently, so each one using that state holds prMu throughout.
	prMu sync.Mutex
	// loadGen numbers loads, so one that a later one overtook changes nothing.
	loadGen atomic.Int64
	// prFilesCache holds the raw CommitFile list from the GitHub ListFiles API.
	// Populated lazily by GetPRFiles; cleared on LoadPR.
	prFilesCache []*github.CommitFile
	// viewedFiles holds the files the user marked as viewed on GitHub; filled by GetViewedFiles.
	viewedFiles map[fileID]bool
	// prSubmodules holds the PR's submodule bumps by path, and prSubmoduleOf the bump each file
	// inside one belongs to; both are rebuilt with prFilesCache.
	prSubmodules  map[string]*prSubmodule
	prSubmoduleOf map[*github.CommitFile]*prSubmodule
	// caches holds what no load changes, shared by the workspace's Sessions.
	caches *caches
	// prFilesTruncated is set when the parent PR's file list hit prFileListCap, so bumps may be missing from it.
	prFilesTruncated bool
	// subViewed caches the loaded PR's viewed marks kept in the database (submodule files no
	// submodule PR can hold): file to the fingerprint of the change marked.
	subViewed map[fileID]string
	// subReviewURLs are reviews SubmitReview already posted on submodule PRs while the parent
	// review has yet to go through.
	subReviewURLs []string
	// subCommentURLs are single comments SubmitReview already posted on submodule PRs, likewise.
	subCommentURLs []string
	// orphans are pending reviews failed submits left, on submodule PRs or the loaded one; the next submit deletes them first.
	orphans []orphanReview
	// claimed are the comments and reviews submits already count as posted, so no other draft's reconciliation adopts them.
	claimed map[claim]bool
	// uncertain maps the ID of each draft whose last send may have gone through, unconfirmed because the lookup failed,
	// to that send; the next submit looks for it where it went before doing anything else with the draft.
	uncertain map[int64]*uncertainError
	// parentAttempt is the loaded PR's review whose last send may have gone through, unconfirmed likewise, kept
	// even when it carried no drafts; the next submit looks for it before sending it again.
	parentAttempt *uncertainError
	// immediate maps each single comment PostImmediateComment sent whose outcome is unknown to that send; posting
	// the same comment again looks for it first.
	immediate map[immediateKey]*uncertainError
	// draftSeq numbers pending drafts for DraftCommentDTO.ID.
	draftSeq int64

	// Pending review state. pendingReviewID is 0 when no pending review exists.
	pendingReviewID int64
	// synced is the pending review loaded from GitHub, which submits edit in place; nil when none was.
	synced          *syncedReview
	pendingComments []model.DraftCommentDTO
	// pendingHeadSHA is the commit the drafts' line numbers refer to; the PR head can move before submit.
	pendingHeadSHA string

	// local is set while reviewing a local checkout instead of a PR; see StartLocalReview.
	local atomic.Pointer[localReview]
	// lastLocal is the checkout the drafts and viewed marks belong to, also once it is closed; guarded by prMu.
	lastLocal *localReview
}

// lockLoaded loads the pull request unless it is loaded, and takes prMu, which the caller releases when err is nil.
//
// Error prefixes: "auth:" — no client; else as LoadPR's.
func (s *Session) lockLoaded() error {
	if s.ghClient() == nil {
		return fmt.Errorf("auth: not authenticated")
	}
	if err := s.ensureLoaded(); err != nil {
		return err
	}
	s.prMu.Lock()
	return nil
}

// api returns the GitHub client for a request. Signing out may drop the client after a call checked for one, so
// without any it returns one that refuses every request.
func (s *Session) api() *github.Client {
	if c := s.ghClient(); c != nil {
		return c
	}
	return signedOut
}

var signedOut = must(github.NewClient(github.WithHTTPClient(&http.Client{Transport: refusal{}})))

func must(c *github.Client, err error) *github.Client {
	if err != nil {
		panic(err)
	}
	return c
}

// ErrSignedOut is why a request failed that the user's sign-out overtook.
var ErrSignedOut = errors.New("auth: not authenticated")

// refusal refuses every request: the user signed out.
type refusal struct{}

// RoundTrip fails with ErrSignedOut, by which callers tell a sign-out from a failure of GitHub's.
func (refusal) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, ErrSignedOut
}

// caches holds content addressed by commit, which never changes. Each cache has its own lock.
type caches struct {
	// subChanges holds fetched submodule bumps.
	subChanges subChangesCache
	// headFiles holds GetFileAtHead's files.
	headFiles fileCache
}

// newSession returns the Session of pull request id, or of the local checkout when id is zero.
func newSession(d Deps, id model.PRID, c *caches) *Session {
	s := &Session{
		ctx: d.Ctx, user: d.User, prOwner: id.Owner, prRepo: id.Repo, prNumber: id.Number, caches: c, onChange: d.Changed,
		viewerLogin: d.Login, ignoredLogins: d.Ignored, emit: d.Emit,
	}
	// Each reads the client first: the next account's is there only once retired is set.
	s.ghClient = func() *github.Client {
		c := d.Client()
		if s.retired.Load() {
			return nil
		}
		return c
	}
	s.gitHubHTTP = func() *http.Client {
		c := d.HTTP()
		if s.retired.Load() {
			return &http.Client{Transport: refusal{}}
		}
		return c
	}
	return s
}

// ID names the Session's pull request; it is zero for the local checkout's.
func (s *Session) ID() model.PRID {
	return model.PRID{Owner: s.prOwner, Repo: s.prRepo, Number: s.prNumber}
}

// changed tells the workspace that this Session changed its pull request on GitHub.
func (s *Session) changed() {
	if s.onChange != nil && s.prNumber != 0 {
		s.onChange(s.ID())
	}
}

// Loaded is what a Session has loaded.
type Loaded struct {
	// LocalDir is the checkout under local review, "" when none is.
	LocalDir string
	// PR is the pull request, nil before it is loaded and for a local review.
	PR *model.PullRequestSummary
	// Threads are the pull request's review threads.
	Threads []model.CommentThreadDTO
}

// Loaded returns what s has loaded, without loading anything.
func (s *Session) Loaded() Loaded {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	out := Loaded{PR: s.prCache, Threads: cloneThreads(s.threads)}
	if l := s.local.Load(); l != nil {
		out.LocalDir = l.dir
	}
	return out
}

// Ensure loads the pull request unless it is loaded, and returns what s holds.
//
// Error prefixes: as LoadPR's.
func (s *Session) Ensure() (Loaded, error) {
	if err := s.ensureLoaded(); err != nil {
		return Loaded{}, err
	}
	return s.Loaded(), nil
}

// summary is the loaded pull request, nil before it is loaded.
func (s *Session) summary() *model.PullRequestSummary {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	return s.prCache
}

// Poster finds and creates reviews on any pull request as SubmitReview does, so neither adopts what the
// other posted. Only WithPoster hands one out.
type Poster struct{ a *Session }

// WithPoster runs fn holding the lock SubmitReview holds, so its lookups and posts can't interleave with a
// submit's.
func (s *Session) WithPoster(fn func(Poster) (*github.PullRequestReview, error)) (*github.PullRequestReview, error) {
	s.prMu.Lock()
	defer s.prMu.Unlock()
	return fn(Poster{s})
}

// PostedReview returns the review on owner/repo#number the viewer submitted since start like sent, nil when
// there is none; ctx bounds the lookup.
func (p Poster) PostedReview(ctx context.Context, owner, repo string, number int, sent *github.PullRequestReviewRequest, start time.Time) (*github.PullRequestReview, error) {
	return p.a.postedReview(ctx, owner, repo, number, sent, start)
}

// CreateReview creates req on owner/repo#number, its create request bound to ctx. When a create that fails
// ambiguously can't be looked up either, the error says the outcome is unknown.
func (p Poster) CreateReview(ctx context.Context, owner, repo string, number int, req *github.PullRequestReviewRequest) (*github.PullRequestReview, error) {
	return p.a.createReviewIn(ctx, owner, repo, number, req)
}
