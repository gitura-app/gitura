package ghapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"app/internal/model"
)

type graphQLReviewData struct {
	Repository graphQLRepository `json:"repository"`
}

type graphQLRepository struct {
	PullRequest graphQLPullRequest `json:"pullRequest"`
}

type graphQLPullRequest struct {
	ReviewThreads graphQLThreadConnection `json:"reviewThreads"`
}

type graphQLThreadConnection struct {
	PageInfo graphQLPageInfo `json:"pageInfo"`
	Nodes    []graphQLThread `json:"nodes"`
}

type graphQLPageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type graphQLThread struct {
	ID            string                   `json:"id"`
	IsResolved    bool                     `json:"isResolved"`
	IsOutdated    bool                     `json:"isOutdated"`
	DiffSide      string                   `json:"diffSide"`
	OriginalLine  *int                     `json:"originalLine"`
	OriginalStart *int                     `json:"originalStartLine"`
	StartDiffSide string                   `json:"startDiffSide"`
	SubjectType   string                   `json:"subjectType"`
	Comments      graphQLCommentConnection `json:"comments"`
}

type graphQLCommentConnection struct {
	PageInfo graphQLPageInfo  `json:"pageInfo"`
	Nodes    []graphQLComment `json:"nodes"`
}

type graphQLComment struct {
	ID           string          `json:"id"`
	DatabaseID   int64           `json:"databaseId"`
	State        string          `json:"state"`
	Body         string          `json:"body"`
	Author       graphQLActor    `json:"author"`
	Review       *graphQLReview  `json:"pullRequestReview"`
	Path         string          `json:"path"`
	Line         *int            `json:"line"`
	OriginalLine *int            `json:"originalLine"`
	DiffHunk     string          `json:"diffHunk"`
	CreatedAt    string          `json:"createdAt"` // ISO-8601
	URL          string          `json:"url"`
	ReplyTo      *graphQLReplyTo `json:"replyTo"`
}

type graphQLActor struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
}

type graphQLReplyTo struct {
	DatabaseID int64 `json:"databaseId"`
}

type graphQLReview struct {
	DatabaseID int64 `json:"databaseId"`
}

// reviewThreadsQuery is the GraphQL query for paginated review threads.
// The after argument is omitted on the first page and set to the cursor thereafter.
const reviewThreadsQueryBase = `
query($owner: String!, $repo: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      reviewThreads(first: 50, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          isResolved
          isOutdated
          diffSide
          originalLine
          originalStartLine
          startDiffSide
          subjectType
          comments(first: 100) {
            pageInfo { hasNextPage endCursor }
            nodes {
              id
              databaseId
              state
              body
              author { login avatarUrl }
              pullRequestReview { databaseId }
              path
              line
              originalLine
              diffHunk
              createdAt
              url
              replyTo { databaseId }
            }
          }
        }
      }
    }
  }
}
`

// FetchReviewThreads fetches all review threads for a pull request using the
// GitHub GraphQL API. Results are paginated (50 threads per page).
//
// The progressFn callback is called after each page with (loaded, total) thread
// counts. total is -1 until all pages are fetched (GitHub doesn't return a total
// count in the GraphQL API).
//
// Returns a slice of CommentThreadDTO on success.
// Errors are prefixed with "github:" on API failures or "auth:" on HTTP 401.
func FetchReviewThreads(
	ctx context.Context,
	httpClient *http.Client,
	owner, repo string,
	number int,
	progressFn func(loaded, total int),
) ([]model.CommentThreadDTO, error) {
	threads := []model.CommentThreadDTO{}
	err := forEachThreadPage(ctx, httpClient, owner, repo, number, func(nodes []graphQLThread) {
		for _, node := range nodes {
			threads = append(threads, mapGraphQLThread(node))
		}
		if progressFn != nil {
			progressFn(len(threads), -1)
		}
	})
	if err != nil {
		return nil, err
	}
	return threads, nil
}

// ErrUnheldComments is a pending review holding comments a draft can't, such as a reply to a thread it starts.
var ErrUnheldComments = errors.New("conflict: your pending review on GitHub has comments gitura can't edit; submit or discard it on GitHub")

// FetchPendingReviewDrafts returns the comments of the pending review reviewID as drafts: the threads it starts
// and its replies to other threads.
// The REST review-comments endpoint omits line and side on pending comments, so threads are read instead.
// Errors are prefixed with "github:" on API failures, "auth:" on HTTP 401, and "conflict:" when the
// review holds comments a draft can't (ErrUnheldComments), since submitting would drop them; the drafts it does
// hold are returned with that error.
func FetchPendingReviewDrafts(
	ctx context.Context,
	httpClient *http.Client,
	owner, repo string,
	number int,
	reviewID int64,
) ([]model.DraftCommentDTO, error) {
	var threads []graphQLThread
	err := forEachThreadPage(ctx, httpClient, owner, repo, number, func(nodes []graphQLThread) {
		threads = append(threads, nodes...)
	})
	if err != nil {
		return nil, err
	}
	var drafts []model.DraftCommentDTO
	unheld := 0
	for _, node := range threads {
		if err := fetchRestOfComments(ctx, httpClient, &node); err != nil {
			return nil, err
		}
		d, ok := pendingDrafts(node, reviewID)
		if !ok {
			unheld++
		}
		drafts = append(drafts, d...)
	}
	if unheld > 0 {
		return drafts, ErrUnheldComments
	}
	return drafts, nil
}

// pendingDrafts returns the drafts for reviewID's comments in a thread: the thread itself when reviewID starts it,
// else its replies there. ok is false when the review has a comment in the thread that a draft can't hold.
func pendingDrafts(node graphQLThread, reviewID int64) ([]model.DraftCommentDTO, bool) {
	inReview := func(c graphQLComment) bool { return c.Review != nil && c.Review.DatabaseID == reviewID }
	if len(node.Comments.Nodes) == 0 {
		return nil, true
	}
	root, replies := node.Comments.Nodes[0], node.Comments.Nodes[1:]
	if inReview(root) {
		d, held := startedThread(node, root)
		// A reply to it would be stranded if the review went on GitHub: its thread goes with it.
		return d, held && !slices.ContainsFunc(replies, inReview)
	}
	var drafts []model.DraftCommentDTO
	for _, c := range replies {
		if inReview(c) {
			drafts = append(drafts, model.DraftCommentDTO{Path: root.Path, Body: c.Body, Side: node.DiffSide, ThreadID: node.ID, RemoteID: c.ID})
		}
	}
	return drafts, true
}

const threadCommentsQuery = `
query($id: ID!, $after: String) {
  node(id: $id) {
    ... on PullRequestReviewThread {
      comments(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes { id body path pullRequestReview { databaseId } }
      }
    }
  }
}
`

// fetchRestOfComments appends to node the comments past the first page the threads query returns.
func fetchRestOfComments(ctx context.Context, httpClient *http.Client, node *graphQLThread) error {
	for page := node.Comments.PageInfo; page.HasNextPage; {
		var data struct {
			Node struct {
				Comments graphQLCommentConnection `json:"comments"`
			} `json:"node"`
		}
		if err := runGraphQL(ctx, httpClient, threadCommentsQuery, map[string]any{"id": node.ID, "after": page.EndCursor}, &data); err != nil {
			return err
		}
		node.Comments.Nodes = append(node.Comments.Nodes, data.Node.Comments.Nodes...)
		page = data.Node.Comments.PageInfo
	}
	return nil
}

// startedThread returns the draft for a thread whose first comment, root, the pending review holds.
func startedThread(node graphQLThread, root graphQLComment) ([]model.DraftCommentDTO, bool) {
	d := model.DraftCommentDTO{Path: root.Path, Body: root.Body, Side: node.DiffSide, DiffHunk: root.DiffHunk, RemoteID: root.ID}
	// GitHub reports line 1 on a file thread.
	if node.SubjectType == "FILE" {
		return []model.DraftCommentDTO{d}, true
	}
	if node.OriginalLine == nil {
		return nil, false
	}
	d.Line = *node.OriginalLine
	if node.OriginalStart != nil {
		d.StartLine, d.StartSide = *node.OriginalStart, node.StartDiffSide
	}
	return []model.DraftCommentDTO{d}, true
}

// forEachThreadPage passes each page of the PR's review threads to fn, 50 threads at a time.
func forEachThreadPage(
	ctx context.Context,
	httpClient *http.Client,
	owner, repo string,
	number int,
	fn func([]graphQLThread),
) error {
	var afterCursor *string
	for {
		vars := map[string]any{
			"owner":  owner,
			"repo":   repo,
			"number": number,
			"after":  nil,
		}
		if afterCursor != nil {
			vars["after"] = *afterCursor
		}

		var data graphQLReviewData
		if err := runGraphQL(ctx, httpClient, reviewThreadsQueryBase, vars, &data); err != nil {
			return err
		}
		fn(data.Repository.PullRequest.ReviewThreads.Nodes)

		pageInfo := data.Repository.PullRequest.ReviewThreads.PageInfo
		if !pageInfo.HasNextPage {
			return nil
		}
		afterCursor = &pageInfo.EndCursor
	}
}

// mapGraphQLThread converts a GraphQL thread node to a CommentThreadDTO.
func mapGraphQLThread(node graphQLThread) model.CommentThreadDTO {
	if len(node.Comments.Nodes) == 0 {
		return model.CommentThreadDTO{
			NodeID:   node.ID,
			Resolved: node.IsResolved,
			Comments: []model.ReviewCommentDTO{},
		}
	}

	root := node.Comments.Nodes[0]
	line := 0
	outdated := node.IsOutdated
	if root.Line != nil {
		line = *root.Line
	} else if root.OriginalLine != nil {
		line = *root.OriginalLine
		outdated = true
	}

	if node.SubjectType == "FILE" {
		line, outdated = 0, node.IsOutdated
	}

	side := node.DiffSide
	if side == "" {
		side = "RIGHT"
	}

	comments := make([]model.ReviewCommentDTO, 0, len(node.Comments.Nodes))
	for _, c := range node.Comments.Nodes {
		var replyToID int64
		var reviewID int64
		if c.ReplyTo != nil {
			replyToID = c.ReplyTo.DatabaseID
		}
		if c.Review != nil {
			reviewID = c.Review.DatabaseID
		}
		comments = append(comments, model.ReviewCommentDTO{
			ID:           c.DatabaseID,
			InReplyToID:  replyToID,
			ReviewID:     reviewID,
			Body:         c.Body,
			AuthorLogin:  c.Author.Login,
			AuthorAvatar: c.Author.AvatarURL,
			DiffHunk:     c.DiffHunk,
			CreatedAt:    c.CreatedAt,
			IsSuggestion: strings.Contains(c.Body, "```suggestion"),
			HTMLURL:      c.URL,
			Pending:      c.State == "PENDING",
		})
	}

	return model.CommentThreadDTO{
		RootID:   root.DatabaseID,
		ReviewID: comments[0].ReviewID,
		NodeID:   node.ID,
		Comments: comments,
		Resolved: node.IsResolved,
		Path:     root.Path,
		Line:     line,
		Side:     side,
		Outdated: outdated,
	}
}
