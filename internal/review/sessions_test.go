package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
)

func prID(number int) model.PRID { return model.PRID{Owner: "o", Repo: "r", Number: number} }

// fakePRs answers for pull requests o/r#1, #2 and so on, each at head "sha<number>" with review thread <number>0 and
// file a.txt, and records the writes. before, when set, runs ahead of each REST answer.
type fakePRs struct {
	before func(w http.ResponseWriter, r *http.Request) (answered bool)
	loads  atomic.Int32

	mu     sync.Mutex
	writes []string
}

func (f *fakePRs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if f.before != nil && f.before(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.writes = append(f.writes, r.Method+" "+r.URL.Path+" "+string(body))
		f.mu.Unlock()
	}
	var number int
	path := r.URL.Path
	switch {
	case strings.HasSuffix(path, "/files"):
		_, _ = w.Write([]byte(`[{"filename":"a.txt","status":"modified","patch":"@@ -1 +1 @@\n-a\n+b"}]`))
	case strings.HasSuffix(path, "/merge"):
		_, _ = w.Write([]byte(`{"merged":true}`))
	case isReply(r):
		_, _ = w.Write([]byte(`{"id":77,"body":"ok","user":{"login":"me"},"html_url":"https://github.com/o/r/pull/1#r77"}`))
	case r.Method == http.MethodGet && scan(path, &number):
		f.loads.Add(1)
		_, _ = fmt.Fprintf(w, `{"number":%d,"title":"PR %d","state":"open","head":{"sha":"sha%d","ref":"feat%d"},"base":{"ref":"main"}}`, number, number, number, number)
	default:
		_, _ = w.Write([]byte(`[]`))
	}
}

// isReply reports whether r posts a review comment, which only a reply does here.
func isReply(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/comments") && strings.Contains(r.URL.Path, "/pulls/")
}

func scan(path string, number *int) bool {
	n, err := fmt.Sscanf(path, "/repos/o/r/pulls/%d", number)
	return n == 1 && err == nil && path == fmt.Sprintf("/repos/o/r/pulls/%d", *number)
}

func (f *fakePRs) written() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.writes...)
}

// sessionsOn returns a workspace signed in as "me" to f, whose review threads come from the GraphQL endpoint.
func sessionsOn(t *testing.T, f *fakePRs) *Sessions {
	t.Helper()
	fakeGraphQL(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables struct {
				Number int `json:"number"`
			} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		n := req.Variables.Number * 10
		_, _ = fmt.Fprintf(w, `{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[
			{"id":"T%d","comments":{"pageInfo":{"hasNextPage":false},"nodes":[{"databaseId":%d,"path":"a.txt","body":"fix","author":{"login":"ann"}}]}}]}}}}}`, n, n)
	})
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithURLs(&base, nil))
	require.NoError(t, err)
	d := signIn(&Session{ctx: t.Context()}, client, "me")
	return NewSessions(Deps{
		Ctx: t.Context(), Client: d.ghClient, HTTP: d.gitHubHTTP, Login: d.viewerLogin, Ignored: d.ignoredLogins, Emit: d.emit,
	})
}

func draftOn(t *testing.T, s *Sessions, number int, body string) error {
	t.Helper()
	return s.With(prID(number), func(pr *Session) error {
		_, err := pr.AddDraftComment(model.DraftCommentDTO{Path: "a.txt", Line: 1, Side: "RIGHT", Body: body})
		return err
	})
}

func TestSessionsWith_TwoPRsOpen_ActOnlyOnTheOneNamed(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)
	require.NoError(t, draftOn(t, s, 1, "on one"))
	require.NoError(t, draftOn(t, s, 2, "on two"))

	require.NoError(t, s.With(prID(1), func(pr *Session) error {
		pending, err := pr.SyncPendingReview()
		assert.Equal(t, []string{"on one", "sha1"}, []string{pending.Comments[0].Body, pending.HeadSHA})
		return errors.Join(err, pr.MergePR("squash", "sha1", nil))
	}))

	writes := f.written()
	require.Len(t, writes, 1)
	assert.True(t, strings.HasPrefix(writes[0], "PUT /repos/o/r/pulls/1/merge "), writes[0])
	assert.Contains(t, writes[0], "sha1")
}

func TestSessionsWith_NameInAnotherCase_IsTheSamePR(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)
	require.NoError(t, draftOn(t, s, 1, "x"))

	require.NoError(t, s.With(model.PRID{Owner: "O", Repo: "R", Number: 1}, func(pr *Session) error {
		pending, err := pr.SyncPendingReview()
		assert.Len(t, pending.Comments, 1)
		return err
	}))
	assert.Equal(t, int32(1), f.loads.Load())
}

func TestSessionsWith_InvalidID_IsRefused(t *testing.T) {
	s := NewSessions(Deps{Ctx: t.Context()})
	for _, id := range []model.PRID{{}, {Owner: "o", Repo: "r"}, {Owner: "..", Repo: "r", Number: 1}, {Owner: "o/x", Repo: "r", Number: 1}, {Owner: "o", Repo: "r?a", Number: 1}} {
		err := s.With(id, func(*Session) error { return nil })
		assert.ErrorContains(t, err, "validation:", id)
	}
}

func TestEnsureLoaded_CallsArriveTogether_ShareOneLoad(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			assert.NoError(t, s.With(prID(1), func(pr *Session) error {
				_, err := pr.GetPRFiles()
				_, terr := pr.GetCommentThreads(true)
				return errors.Join(err, terr)
			}))
		})
	}
	wg.Wait()

	assert.Equal(t, int32(1), f.loads.Load())
}

func TestEnsureLoaded_LoadOvertakenByARefresh_WaitsForTheRefresh(t *testing.T) {
	first, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f := &fakePRs{before: func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/repos/o/r/pulls/1" {
			slow := false
			once.Do(func() { slow = true })
			if slow {
				close(first)
				<-release
			}
		}
		return false
	}}
	s := sessionsOn(t, f)
	ensured := make(chan error, 1)
	go func() {
		ensured <- s.With(prID(1), func(pr *Session) error {
			_, err := pr.GetPROverview(true)
			return err
		})
	}()
	<-first

	require.NoError(t, s.With(prID(1), func(pr *Session) error {
		_, err := pr.LoadPR()
		return err
	}))
	close(release)

	assert.NoError(t, <-ensured, "superseded is no failure for a call that only needs the PR loaded")
}

func TestEnsureLoaded_LoadFails_ReportsItAndTriesAgainNextTime(t *testing.T) {
	var down atomic.Bool
	down.Store(true)
	f := &fakePRs{before: func(w http.ResponseWriter, _ *http.Request) bool {
		if down.Load() {
			w.WriteHeader(http.StatusNotFound)
		}
		return down.Load()
	}}
	s := sessionsOn(t, f)
	overview := func(pr *Session) error {
		_, err := pr.GetPROverview(true)
		return err
	}

	require.ErrorContains(t, s.With(prID(1), overview), "notfound:")
	down.Store(false)
	assert.NoError(t, s.With(prID(1), overview))
}

func TestReloadReviewActivity_ReplyPostedWhileItRuns_KeepsTheReply(t *testing.T) {
	f := &fakePRs{}
	s := sessionsOn(t, f)
	require.NoError(t, s.With(prID(1), func(pr *Session) error {
		_, err := pr.Ensure()
		require.NoError(t, err)
		posted := false
		f.before = func(_ http.ResponseWriter, r *http.Request) bool {
			if !posted && strings.HasSuffix(r.URL.Path, "/issues/1/comments") {
				posted = true
				_, err := pr.ReplyToComment(10, "ok")
				assert.NoError(t, err)
			}
			return false
		}
		threads, err := pr.ReloadReviewActivity()
		require.True(t, posted)
		assert.Len(t, threads[0].Comments, 2, "the fetch read the thread before the reply")
		return err
	}))
}

func TestReplyToComment_AnswerLost_FindsThePostedReply(t *testing.T) {
	f := &fakePRs{}
	posts := 0
	f.before = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case isReply(r):
			posts++
			w.WriteHeader(http.StatusBadGateway)
			return true
		case r.URL.Path == "/repos/o/r/pulls/1/comments":
			_, _ = fmt.Fprintf(w, `[{"id":5,"in_reply_to_id":10,"body":"ok","user":{"login":"ann"},"created_at":%q},
				{"id":6,"in_reply_to_id":10,"body":"ok","user":{"login":"me"},"created_at":%q,"html_url":"u6"}]`, stamp(0), stamp(0))
			return true
		}
		return false
	}
	s := sessionsOn(t, f)

	require.NoError(t, s.With(prID(1), func(pr *Session) error {
		reply, err := pr.ReplyToComment(10, "ok")
		assert.Equal(t, int64(6), reply.ID)
		assert.Equal(t, "u6", reply.HTMLURL)
		return err
	}))
	assert.Equal(t, 1, posts)
}

func TestReplyToComment_AnswerAndLookupLost_IsUncertainAndFindReplySettlesIt(t *testing.T) {
	f := &fakePRs{}
	var up atomic.Bool
	f.before = func(w http.ResponseWriter, r *http.Request) bool {
		lookup := r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/1/comments"
		if isReply(r) || lookup && !up.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		if lookup {
			_, _ = fmt.Fprintf(w, `[{"id":3,"in_reply_to_id":10,"body":"ok","user":{"login":"me"},"created_at":%q},
				{"id":6,"in_reply_to_id":10,"body":"ok\r\n","user":{"login":"me"},"created_at":%q}]`, stamp(-time.Hour), stamp(0))
		}
		return lookup
	}
	s := sessionsOn(t, f)
	start := time.Now()

	require.NoError(t, s.With(prID(1), func(pr *Session) error {
		_, err := pr.ReplyToComment(10, "ok")
		require.Error(t, err)
		assert.True(t, Uncertain(err))
		up.Store(true)
		reply, ok, err := pr.FindReply(t.Context(), 10, "ok", start)
		assert.True(t, ok)
		assert.Equal(t, int64(6), reply.ID, "an equal reply from before the send is another one")
		return err
	}))
}

func TestSessions_ManyIdle_DropsTheLongestUnusedButNeverAnUnsentReview(t *testing.T) {
	s := sessionsOn(t, &fakePRs{})
	now := time.Now()
	s.now = func() time.Time { return now }
	require.NoError(t, draftOn(t, s, 1, "unsent"))
	touch := func(number int) error { return s.With(prID(number), func(*Session) error { return nil }) }
	for n := 2; n <= maxIdle+3; n++ {
		now = now.Add(time.Second)
		require.NoError(t, touch(n))
	}
	assert.Len(t, s.open, maxIdle+3, "all were used just now")

	now = now.Add(time.Hour)
	require.NoError(t, touch(1000))

	assert.Len(t, s.open, maxIdle+1, "the unsent review doesn't count as idle")
	assert.Contains(t, s.open, prID(1).Key())
	assert.NotContains(t, s.open, prID(2).Key())
	assert.Contains(t, s.open, prID(maxIdle+3).Key())
}

func TestSessions_UnsentReviewsOnTooManyPRs_RefusesAnother(t *testing.T) {
	s := NewSessions(Deps{Ctx: t.Context()})
	for n := 1; n <= maxHolding; n++ {
		require.NoError(t, s.With(prID(n), func(pr *Session) error {
			pr.pendingComments = []model.DraftCommentDTO{{Body: "x"}}
			return nil
		}))
	}
	nothing := func(*Session) error { return nil }

	require.ErrorIs(t, s.With(prID(maxHolding+1), nothing), errTooManyDrafts)
	assert.NoError(t, s.With(prID(1), nothing), "the ones open stay usable")
}

func TestSessionsForget_UnsentReview_IsGone(t *testing.T) {
	s := sessionsOn(t, &fakePRs{})
	require.NoError(t, draftOn(t, s, 1, "mine"))
	_, ok := s.Peek(prID(1))
	require.True(t, ok)

	s.Forget()

	_, ok = s.Peek(prID(1))
	assert.False(t, ok)
	require.NoError(t, s.With(prID(1), func(pr *Session) error {
		pending, err := pr.SyncPendingReview()
		assert.False(t, pending.HasPending)
		return err
	}))
}

func TestSessions_Changes_AreReportedWithTheirPR(t *testing.T) {
	s := sessionsOn(t, &fakePRs{})
	var changed []string
	s.deps.Changed = func(id model.PRID) { changed = append(changed, id.String()) }

	require.NoError(t, s.With(prID(2), func(pr *Session) error {
		_, err := pr.ReplyToComment(20, "ok")
		return errors.Join(err, pr.MergePR("merge", "sha2", nil))
	}))
	assert.Equal(t, []string{"o/r#2", "o/r#2"}, changed)
}

func TestLocal_NothingOpen_SaysSo(t *testing.T) {
	local := sessionsOn(t, &fakePRs{}).Local()

	_, err := local.GetPRFiles()
	assert.ErrorIs(t, err, errNoLocal)
	_, err = local.SyncPendingReview()
	assert.ErrorIs(t, err, errNoLocal)
	_, err = local.AddDraftComment(model.DraftCommentDTO{Path: "a", Line: 1, Side: "RIGHT", Body: "x"})
	assert.ErrorIs(t, err, errNoLocal)
}

func TestSessionMergePR_Stacked_MergesOnlyWhatWasAgreed(t *testing.T) {
	below := `{"number":1,"state":"open","head":{"sha":"sha1"}}`
	f := &fakePRs{before: func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/repos/o/r/pulls/2":
			_, _ = w.Write([]byte(`{"number":2,"state":"open","head":{"sha":"sha2"},"base":{"ref":"feat1"},"stack":{"number":7,"position":2,"size":3,"base":{"ref":"main"}}}`))
		case "/repos/o/r/stacks/7":
			_, _ = fmt.Fprintf(w, `{"number":7,"pull_requests":[{"number":9,"state":"closed"},%s,{"number":2,"state":"open","head":{"sha":"sha2"}},{"number":3,"state":"open"}]}`, below)
		case "/repos/o/r/pulls/2/merge-async":
			_, _ = w.Write([]byte(`{"status":"merged","details":{"message":"Merged"}}`))
		default:
			return false
		}
		return true
	}}
	s := sessionsOn(t, f)
	require.NoError(t, s.With(prID(2), func(pr *Session) error {
		stack, err := pr.GetPRStack()
		require.NoError(t, err)
		agreed := StackToMerge(stack, 2)
		assert.Len(t, agreed, 2)
		require.NoError(t, pr.MergePR("squash", "sha2", agreed))

		for name, now := range map[string]string{
			"another below": below + `,{"number":4,"state":"open","head":{"sha":"sha4"}}`,
			"pushed below":  `{"number":1,"state":"open","head":{"sha":"later"}}`,
		} {
			below = now
			require.ErrorContains(t, pr.MergePR("squash", "sha2", agreed), "conflict:", name)
		}
		return nil
	}))
}
