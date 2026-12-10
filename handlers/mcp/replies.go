package mcp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"app/internal/app"
	"app/internal/inbox"
	"app/internal/model"
	"app/services"
)

// RepliesPath is where a bridge collects the responses to items whose reply command it keeps.
const RepliesPath = "/mcp/replies"

// defaultReplyWait is how long a bridge's GET waits for a response when it names no wait.
const defaultReplyWait = 50

// Finished is how a bridge's run of a reply command ended, for the reply ID.
type Finished struct {
	ID        int64  `json:"id"`
	ExitCode  int    `json:"exit_code"`
	Cancelled bool   `json:"cancelled"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
}

// Replies serves the bridges (`gitura mcp --server`) that keep reply commands on their machines, to their
// tokens: GET waits up to ?wait= seconds (capped like wait_for_*) for the responses queued for the token's
// client, and POST reports how one's command ended, which takes it off the queue.
func Replies() http.Handler {
	return requireToken(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		a := workspace(req)
		if a == nil {
			fail(w, http.StatusUnauthorized, errors.New("auth: the token's user is gone"))
			return
		}
		store, err := app.InboxOf(a)
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		client, ok := auth.TokenInfoFromContext(req.Context()).Extra[app.ClientIDKey].(string)
		if !ok || client == "" {
			fail(w, http.StatusUnauthorized, errors.New("auth: the token names no client"))
			return
		}
		switch req.Method {
		case http.MethodGet:
			waitReplies(w, req, store, client)
		case http.MethodPost:
			finishReply(w, req, store, client)
		default:
			w.Header().Set("Allow", "GET, POST")
			fail(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	}))
}

func waitReplies(w http.ResponseWriter, req *http.Request, store *inbox.Store, client string) {
	replies, err := store.WaitReplies(req.Context(), client, replyWait(req))
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"replies": replies})
}

func finishReply(w http.ResponseWriter, req *http.Request, store *inbox.Store, client string) {
	var in Finished
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	r := model.RunResult{ExitCode: in.ExitCode, Cancelled: in.Cancelled, Stdout: in.Stdout, Stderr: in.Stderr}
	switch err := store.FinishReply(req.Context(), client, in.ID, r); {
	case errors.Is(err, inbox.ErrNoReply):
		fail(w, http.StatusNotFound, err)
	case err != nil:
		fail(w, http.StatusInternalServerError, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// replyWait is the GET's ?wait=, at most the server's cap on agents' waits.
func replyWait(req *http.Request) time.Duration {
	wait, err := strconv.Atoi(req.URL.Query().Get("wait"))
	if err != nil || wait <= 0 {
		wait = defaultReplyWait
	}
	wait = min(wait, 300)
	if limit := services.From(req.Context()).Guards.MaxWaitSeconds; limit > 0 {
		wait = min(wait, limit)
	}
	return time.Duration(wait) * time.Second
}

func fail(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": err.Error()})
}
