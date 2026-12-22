package testgithub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Comment is a review comment on a Talk.
type Comment struct {
	ID, ReplyTo int64
	Author      string
	Body        string
	At          time.Time
	// Pending is set on a comment of the author's unsubmitted review.
	Pending bool
}

// Talk is a GitHub on which pull request o/r#1 has review threads that take replies and can be resolved. Its zero
// value has none; Say adds them. Each token's user is named like the token.
type Talk struct {
	// Break, when set, sees each request first and answers it with the status it returns, unless that is 0. A write
	// broken with After set is done all the same.
	Break func(r *http.Request) (status int, after bool)

	mu       sync.Mutex
	comments []Comment
	resolved map[int64]bool
	nextID   int64
}

// Say adds a comment by author, on a new thread when replyTo is 0, and returns its ID.
func (k *Talk) Say(author, body string, replyTo int64) int64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.say(author, body, replyTo).ID
}

// Draft adds a comment of author's unsubmitted review, as Say does.
func (k *Talk) Draft(author, body string, replyTo int64) int64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	id := k.say(author, body, replyTo).ID
	k.comments[len(k.comments)-1].Pending = true
	return id
}

func (k *Talk) say(author, body string, replyTo int64) Comment {
	k.nextID++
	c := Comment{ID: k.nextID, ReplyTo: replyTo, Author: author, Body: body, At: time.Now()}
	k.comments = append(k.comments, c)
	return c
}

// Comments returns every comment, oldest first.
func (k *Talk) Comments() []Comment {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]Comment{}, k.comments...)
}

// Resolved reports whether the thread whose first comment is root is resolved.
func (k *Talk) Resolved(root int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.resolved[root]
}

// ServeHTTP answers one request.
func (k *Talk) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if k.Break != nil {
		status, after := k.Break(r)
		if status != 0 {
			if after {
				k.answer(r)
			}
			w.WriteHeader(status)
			return
		}
	}
	_ = json.NewEncoder(w).Encode(k.answer(r))
}

var commentPath = regexp.MustCompile(`^/repos/[oO]/[rR]/pulls/comments/(\d+)$`)

func (k *Talk) answer(r *http.Request) any {
	k.mu.Lock()
	defer k.mu.Unlock()
	viewer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	path := strings.ToLower(r.URL.Path)
	if m := commentPath.FindStringSubmatch(path); m != nil {
		return k.edit(r, m[1])
	}
	switch path {
	case "/user":
		return map[string]string{"login": viewer}
	case "/graphql":
		return k.graphQL(r)
	case "/repos/o/r/pulls/1":
		return map[string]any{"number": 1, "title": "Talk", "body": "The description", "state": "open", "head": map[string]string{"sha": "sha1", "ref": "feat"}, "base": map[string]string{"ref": "main"}}
	case "/repos/o/r/pulls/1/comments":
		if r.Method == http.MethodPost {
			var in struct {
				Body      string `json:"body"`
				InReplyTo int64  `json:"in_reply_to"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			return rest(k.say(viewer, in.Body, in.InReplyTo))
		}
		out := []any{}
		for _, c := range k.comments {
			out = append(out, rest(c))
		}
		return out
	}
	return []any{}
}

func (k *Talk) edit(r *http.Request, id string) any {
	for i := range k.comments {
		if strconv.FormatInt(k.comments[i].ID, 10) != id {
			continue
		}
		if r.Method == http.MethodPatch {
			var in struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			k.comments[i].Body = in.Body
		}
		return rest(k.comments[i])
	}
	return map[string]string{}
}

func rest(c Comment) map[string]any {
	return map[string]any{
		"id": c.ID, "in_reply_to_id": c.ReplyTo, "body": c.Body, "user": map[string]string{"login": c.Author},
		"created_at": c.At.UTC().Format(time.RFC3339), "html_url": fmt.Sprintf("https://github.com/o/r/pull/1#discussion_r%d", c.ID),
	}
}

func (k *Talk) graphQL(r *http.Request) any {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.Contains(req.Query, "esolveReviewThread") {
		for _, v := range req.Variables {
			if id, ok := strings.CutPrefix(fmt.Sprint(v), "T"); ok {
				root, _ := strconv.ParseInt(id, 10, 64)
				if k.resolved == nil {
					k.resolved = map[int64]bool{}
				}
				k.resolved[root] = !strings.Contains(req.Query, "unresolveReviewThread")
			}
		}
		return map[string]any{"data": map[string]any{}}
	}
	nodes := k.threads()
	data := map[string]any{"repository": map[string]any{"pullRequest": map[string]any{"reviewThreads": map[string]any{"nodes": nodes}}}}
	for name := range req.Variables {
		if i, ok := strings.CutPrefix(name, "number"); ok && i != "" {
			data["a"+i] = map[string]any{"pullRequest": map[string]any{"title": "Talk", "state": "OPEN", "headRefOid": "sha1", "headRefName": "feat", "baseRefName": "main", "reviewThreads": map[string]any{"totalCount": len(nodes), "nodes": nodes}}}
		}
	}
	return map[string]any{"data": data}
}

func (k *Talk) threads() []any {
	nodes := []any{}
	for _, root := range k.comments {
		if root.ReplyTo != 0 {
			continue
		}
		comments := []any{}
		state := map[bool]string{true: "PENDING", false: "SUBMITTED"}
		for _, c := range k.comments {
			if c.ID == root.ID || c.ReplyTo == root.ID {
				comments = append(comments, map[string]any{
					"databaseId": c.ID, "state": state[c.Pending], "body": c.Body, "path": "a.txt", "line": 1, "diffHunk": "@@ -1 +1 @@\n+b",
					"author": map[string]string{"login": c.Author}, "createdAt": c.At.UTC().Format(time.RFC3339),
				})
			}
		}
		nodes = append(nodes, map[string]any{
			"id": fmt.Sprintf("T%d", root.ID), "isResolved": k.resolved[root.ID], "diffSide": "RIGHT", "comments": map[string]any{"nodes": comments},
		})
	}
	return nodes
}
