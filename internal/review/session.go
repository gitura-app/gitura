// Package review is the PR review engine behind one user's workspace: the pull request or local checkout
// loaded, its files, threads and viewed marks, and the pending review with its submodule routing.
package review

import (
	"context"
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
}

// Session is one user's review engine: the loaded PR or local checkout and the pending review on it.
type Session struct {
	ctx  context.Context
	user int64

	ghClient      func() *github.Client
	gitHubHTTP    func() *http.Client
	viewerLogin   func() (string, error)
	ignoredLogins func() map[string]struct{}
	emit          func(name string, data ...any)

	// Cached PR data populated by LoadPR.
	prOwner       string
	prRepo        string
	prNumber      int
	prCache       *model.PullRequestSummary
	threads       []model.CommentThreadDTO
	issueComments []model.IssueCommentDTO
	reviews       []model.ReviewDTO
	// commits is filled lazily by GetPRTimeline; cleared on LoadPR.
	commits []model.CommitDTO

	// prMu guards the loaded PR's identity above, its file state below from prFilesCache to subViewed and
	// the files it holds, and the pending review state; Wails runs bound calls concurrently, so each one
	// using that state holds prMu throughout.
	prMu sync.Mutex
	// loadGen numbers LoadPR calls, so a load that a later one overtook leaves the loaded PR alone.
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
	// subChanges caches fetched submodule bumps across LoadPR.
	subChanges subChangesCache
	// prFilesTruncated is set when the parent PR's file list hit prFileListCap, so bumps may be missing from it.
	prFilesTruncated bool
	// subViewed caches the loaded PR's viewed marks kept in the database (submodule files no
	// submodule PR can hold): file to the fingerprint of the change marked.
	subViewed map[fileID]string
	// headFiles caches GetFileAtHead across loads; it has its own lock, so reads don't hold prMu.
	headFiles fileCache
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
}

// New returns a Session with nothing loaded.
func New(d Deps) *Session {
	return &Session{
		ctx: d.Ctx, user: d.User,
		ghClient: d.Client, gitHubHTTP: d.HTTP, viewerLogin: d.Login, ignoredLogins: d.Ignored, emit: d.Emit,
	}
}

// Loaded is what a Session has loaded, read without its lock.
type Loaded struct {
	// LocalDir is the checkout under local review, "" when none is.
	LocalDir string
	// Owner, Repo and Number name the PR loaded last; Number is 0 before any is.
	Owner, Repo string
	Number      int
	// PR is the loaded PR, nil before LoadPR or once a local review replaced it.
	PR *model.PullRequestSummary
	// Threads are the loaded PR's review threads.
	Threads []model.CommentThreadDTO
}

// Loaded returns what a has loaded.
func (s *Session) Loaded() Loaded {
	out := Loaded{Owner: s.prOwner, Repo: s.prRepo, Number: s.prNumber, PR: s.prCache, Threads: s.threads}
	if l := s.local.Load(); l != nil {
		out.LocalDir = l.dir
	}
	return out
}

// IsPR reports whether l is PR owner/repo#number, loaded and not replaced by a local review.
func (l Loaded) IsPR(owner, repo string, number int) bool {
	return l.PR != nil && l.Owner == owner && l.Repo == repo && l.Number == number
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
