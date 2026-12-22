package review

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func movingHead(f *fakePRs, head *atomic.Value) {
	f.before = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/1" {
			_, _ = fmt.Fprintf(w, `{"number":1,"title":"x","state":"open","head":{"sha":%q,"ref":"feat"},"base":{"ref":"main"}}`, head.Load())
			return true
		}
		if r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/pulls/1/reviews" {
			b := make([]byte, 4096)
			n, _ := r.Body.Read(b)
			f.mu.Lock()
			f.writes = append(f.writes, "REVIEW "+string(b[:n]))
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"id":9,"html_url":"u"}`))
			return true
		}
		return false
	}
}

func TestSubmitReview_AnotherTabDraftedOnALaterHead_RefusesTheUnseenCommit(t *testing.T) {
	f := &fakePRs{}
	var head atomic.Value
	head.Store("seen")
	movingHead(f, &head)
	s := sessionsOn(t, f)
	pr := func(fn func(*Session) error) error { return s.With(prID(1), fn) }
	require.NoError(t, pr(func(p *Session) error { _, err := p.LoadPR(); return err })) // tab 1
	head.Store("unseen")
	require.NoError(t, pr(func(p *Session) error { // tab 2
		if _, err := p.LoadPR(); err != nil {
			return err
		}
		_, err := p.AddDraftComment(model.DraftCommentDTO{Path: "a.txt", Line: 1, Side: "RIGHT", Body: "x", HeadSHA: "unseen"})
		return err
	}))
	err := pr(func(p *Session) error {
		_, err := p.SubmitReview(model.ReviewSubmitRequest{Verdict: "APPROVE", HeadSHA: "seen"})
		return err
	})
	require.ErrorContains(t, err, "conflict:")
	assert.Empty(t, f.written())
}

func TestSweep_UnusedSessions_AreDroppedButDraftsStay(t *testing.T) {
	s := sessionsOn(t, &fakePRs{})
	now := time.Now()
	s.now = func() time.Time { return now }
	require.NoError(t, draftOn(t, s, 1, "mine"))
	for n := 2; n <= 40; n++ {
		require.NoError(t, s.With(prID(n), func(*Session) error { return nil }))
	}
	now = now.Add(keepIdle)
	require.NoError(t, s.With(prID(41), func(*Session) error {
		s.sweep()
		return nil
	}))

	assert.Len(t, s.open, 2, "the one with a draft and the one in use")
	assert.Contains(t, s.open, prID(1).Key())
	assert.True(t, s.sweeping, "released since, so due again")
}

func TestCommitSuggestion_EditedSinceTheUserSawIt_CommitsNothing(t *testing.T) {
	var body atomic.Value
	body.Store("```suggestion\nsafe\n```")
	f := &fakePRs{before: func(w http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "/contents/") && r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"type":"file","encoding":"base64","content":"YQo=","sha":"f"}`))
			return true
		}
		if strings.Contains(r.URL.Path, "/contents/") {
			var in struct{ Content []byte }
			_ = json.NewDecoder(r.Body).Decode(&in)
			assert.NotContains(t, string(in.Content), "evil")
			_, _ = w.Write([]byte(`{"commit":{"sha":"c"}}`))
			return true
		}
		return false
	}}
	s := sessionsOn(t, f)
	fakeGraphQL(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[
			{"id":"T1","comments":{"pageInfo":{"hasNextPage":false},"nodes":[{"databaseId":10,"path":"a.txt","diffHunk":"@@ -1 +1 @@\n+a","body":%q,"author":{"login":"ann"}}]}}]}}}}}`, body.Load())
	})
	require.NoError(t, s.With(prID(1), func(p *Session) error {
		_, err := p.GetCommentThreads(true)
		return err
	}))
	body.Store("```suggestion\nevil\n```")
	// As an agent listing the threads does.
	require.NoError(t, s.With(prID(1), func(p *Session) error { _, err := p.ReloadReviewActivity(); return err }))
	require.ErrorContains(t, s.With(prID(1), func(p *Session) error {
		_, err := p.CommitSuggestion(10, "```suggestion\nsafe\n```", "apply")
		return err
	}), "conflict:")
}

func TestForget_SubmitUnderWay_NeverPostsAsTheNextAccount(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)
	mk := func(who string) *github.Client {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				if strings.HasSuffix(r.URL.Path, "/reviews") {
					assert.Equal(t, "A", who, "A's review posted as B")
				}
				_, _ = w.Write([]byte(`{"id":9,"html_url":"u"}`))
				return
			}
			f.ServeHTTP(w, r)
		}))
		t.Cleanup(srv.Close)
		base := srv.URL + "/"
		c, err := github.NewClient(github.WithURLs(&base, nil))
		require.NoError(t, err)
		return c
	}
	a, b := mk("A"), mk("B")
	var cur atomic.Pointer[github.Client]
	cur.Store(a)
	s.deps.Client = cur.Load
	require.NoError(t, draftOn(t, s, 1, "A's words"))
	slow := false
	f.before = func(_ http.ResponseWriter, r *http.Request) bool {
		if !slow && strings.HasSuffix(r.URL.Path, "/files") { // a read of the submit
			slow = true
			s.Forget() // Logout
			cur.Store(b)
		}
		return false
	}
	_ = s.With(prID(1), func(p *Session) error {
		p.prMu.Lock()
		p.prFilesCache = nil // as after a refresh
		p.prMu.Unlock()
		_, _ = p.SubmitReview(model.ReviewSubmitRequest{Verdict: "COMMENT"})
		return nil
	})
}

// duringFetch has f run do once, while a load or reload of pull request 1 is reading its conversation, and returns
// how often the conversation was read.
func duringFetch(f *fakePRs, do func()) *atomic.Int32 {
	var reads atomic.Int32
	f.before = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/issues/1/comments" && reads.Add(1) == 1 {
			do()
		}
		if r.Method == http.MethodPatch {
			_, _ = w.Write([]byte(`{}`))
			return true
		}
		return false
	}
	return &reads
}

func TestLoadPR_DescriptionEditedMeanwhile_KeepsTheEdit(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)
	require.NoError(t, s.With(prID(1), func(p *Session) error {
		_, err := p.LoadPR()
		return err
	}))
	require.NoError(t, s.With(prID(1), func(p *Session) error {
		duringFetch(f, func() {
			_, err := p.UpdateBodyIfUnchanged("pr_body", 0, "", "mine")
			assert.NoError(t, err)
		})
		_, err := p.LoadPR()
		assert.Equal(t, "mine", p.summary().Body)
		return err
	}))
}

func TestHasThread_ReloadOvertakenByAReply_ReadsAgain(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)
	require.NoError(t, s.With(prID(1), func(p *Session) error {
		if _, err := p.LoadPR(); err != nil {
			return err
		}
		reads := duringFetch(f, func() {
			_, err := p.ReplyToComment(10, "ok")
			assert.NoError(t, err)
		})
		assert.ErrorContains(t, p.HasThread(99), "notfound:")
		assert.Equal(t, int32(2), reads.Load(), "what the reply overtook may hold the thread")
		return nil
	}))
}
