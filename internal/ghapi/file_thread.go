package ghapi

import (
	"context"
	"errors"
	"net/http"

	"app/internal/model"
)

const addFileReviewThreadMutation = `
mutation($reviewID: ID!, $path: String!, $body: String!) {
  addPullRequestReviewThread(input: {pullRequestReviewId: $reviewID, path: $path, body: $body, subjectType: FILE}) {
    thread { id }
  }
}
`

// AddFileReviewThread adds a comment on the whole file at path to the pending review reviewNodeID.
// Returns a "github:" prefixed error on API or HTTP failures.
func AddFileReviewThread(ctx context.Context, httpClient *http.Client, reviewNodeID, path, body string) error {
	return runGraphQL(ctx, httpClient, addFileReviewThreadMutation,
		map[string]any{"reviewID": reviewNodeID, "path": path, "body": body}, nil)
}

const addReviewThreadReplyMutation = `
mutation($reviewID: ID!, $threadID: ID!, $body: String!) {
  addPullRequestReviewThreadReply(input: {pullRequestReviewId: $reviewID, pullRequestReviewThreadId: $threadID, body: $body}) {
    comment { id body }
  }
}
`

// ReviewComment is a review comment as GitHub stored it.
type ReviewComment struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

// errNoComment is a 2xx answer to a comment write that did not identify the comment.
var errNoComment = errors.New("github: GitHub's answer did not identify the comment")

// AddReviewThreadReply adds a reply to thread threadNodeID to the pending review reviewNodeID.
// Returns a "github:" prefixed error on API or HTTP failures.
func AddReviewThreadReply(ctx context.Context, httpClient *http.Client, reviewNodeID, threadNodeID, body string) (ReviewComment, error) {
	var out struct {
		Add struct {
			Comment *ReviewComment `json:"comment"`
		} `json:"addPullRequestReviewThreadReply"`
	}
	if err := runGraphQL(ctx, httpClient, addReviewThreadReplyMutation,
		map[string]any{"reviewID": reviewNodeID, "threadID": threadNodeID, "body": body}, &out); err != nil {
		return ReviewComment{}, err
	}
	if out.Add.Comment == nil || out.Add.Comment.ID == "" {
		return ReviewComment{}, errNoComment
	}
	return *out.Add.Comment, nil
}

const addReviewThreadMutation = `
mutation($reviewID: ID!, $path: String!, $body: String!, $subject: PullRequestReviewThreadSubjectType!,
  $line: Int, $side: DiffSide, $startLine: Int, $startSide: DiffSide) {
  addPullRequestReviewThread(input: {pullRequestReviewId: $reviewID, path: $path, body: $body, subjectType: $subject,
    line: $line, side: $side, startLine: $startLine, startSide: $startSide}) {
    thread { comments(first: 1) { nodes { id body } } }
  }
}
`

// AddReviewThread adds d, a draft that starts a thread, to the pending review reviewNodeID: on its lines, or on
// the whole file when d.Line is 0. It returns the thread's comment.
// Returns a "github:" prefixed error on API or HTTP failures.
func AddReviewThread(ctx context.Context, httpClient *http.Client, reviewNodeID string, d model.DraftCommentDTO) (ReviewComment, error) {
	vars := map[string]any{"reviewID": reviewNodeID, "path": d.Path, "body": d.Body, "subject": "FILE"}
	if d.Line != 0 {
		vars["subject"], vars["line"], vars["side"] = "LINE", d.Line, d.Side
		if d.StartLine > 0 {
			vars["startLine"], vars["startSide"] = d.StartLine, d.StartSide
		}
	}
	var out struct {
		Add struct {
			Thread *struct {
				Comments struct {
					Nodes []ReviewComment `json:"nodes"`
				} `json:"comments"`
			} `json:"thread"`
		} `json:"addPullRequestReviewThread"`
	}
	if err := runGraphQL(ctx, httpClient, addReviewThreadMutation, vars, &out); err != nil {
		return ReviewComment{}, err
	}
	if t := out.Add.Thread; t != nil && len(t.Comments.Nodes) > 0 && t.Comments.Nodes[0].ID != "" {
		return t.Comments.Nodes[0], nil
	}
	return ReviewComment{}, errNoComment
}

const updateReviewCommentMutation = `
mutation($id: ID!, $body: String!) {
  updatePullRequestReviewComment(input: {pullRequestReviewCommentId: $id, body: $body}) { pullRequestReviewComment { id body } }
}
`

// UpdateReviewComment sets the body of review comment commentNodeID, pending ones included, and returns the
// comment.
// Returns a "github:" prefixed error on API or HTTP failures.
func UpdateReviewComment(ctx context.Context, httpClient *http.Client, commentNodeID, body string) (ReviewComment, error) {
	var out struct {
		Update struct {
			Comment *ReviewComment `json:"pullRequestReviewComment"`
		} `json:"updatePullRequestReviewComment"`
	}
	if err := runGraphQL(ctx, httpClient, updateReviewCommentMutation, map[string]any{"id": commentNodeID, "body": body}, &out); err != nil {
		return ReviewComment{}, err
	}
	if out.Update.Comment == nil || out.Update.Comment.ID == "" {
		return ReviewComment{}, errNoComment
	}
	return *out.Update.Comment, nil
}

const deleteReviewCommentMutation = `
mutation($id: ID!) {
  deletePullRequestReviewComment(input: {id: $id}) { clientMutationId }
}
`

// DeleteReviewComment deletes review comment commentNodeID, pending ones included.
// Returns a "github:" prefixed error on API or HTTP failures.
func DeleteReviewComment(ctx context.Context, httpClient *http.Client, commentNodeID string) error {
	return runGraphQL(ctx, httpClient, deleteReviewCommentMutation, map[string]any{"id": commentNodeID}, nil)
}
