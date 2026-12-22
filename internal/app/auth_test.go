package app

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.laravel.com/auth/social"

	"app/internal/model"
	"app/internal/review"
	"app/internal/testgithub"
	"app/models"
)

func TestLogout_UnsentReview_IsGoneForTheNextAccount(t *testing.T) {
	a := runApp(t)
	id := model.PRID{Owner: "o", Repo: "r", Number: 1}
	require.NoError(t, models.SaveGitHubToken(a.ctx, a.user, &social.Token{Access: "me"}))
	require.NoError(t, a.Reviews().With(id, func(s *review.Session) error {
		_, err := s.AddDraftComment(model.DraftCommentDTO{Path: "a.txt", Line: 1, Side: "RIGHT", Body: "mine"})
		return err
	}))
	_, open := a.Reviews().Peek(id)
	require.True(t, open)

	require.NoError(t, a.Logout())

	assert.Nil(t, a.github())
	assert.Empty(t, a.knownLogin())
	tok, err := models.GitHubToken(a.ctx, a.user)
	require.NoError(t, err)
	assert.Nil(t, tok)
	_, open = a.Reviews().Peek(id)
	assert.False(t, open)

	signInWithToken(t, a, "other")
	require.NoError(t, a.Reviews().With(id, func(s *review.Session) error {
		pending, err := s.SyncPendingReview()
		assert.False(t, pending.HasPending)
		assert.Equal(t, "o/r#1 for other", s.Loaded().PR.Title, "loaded again, as the new account")
		return err
	}))
}

func TestLogout_WatchedPullRequests_AreNoLongerPolled(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newTestApp(t, t.TempDir())
	gh := &testgithub.PRs{}
	testgithub.Serve(t, gh)
	a.PRPoll = 5 * time.Millisecond
	signInWithToken(t, a, "me")
	_, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(1), Watch: true})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return len(gh.Calls()) > 2 }, 5*time.Second, time.Millisecond)

	require.NoError(t, a.Logout())

	time.Sleep(50 * time.Millisecond) // lets a poll already under way finish
	calls := len(gh.Calls())
	time.Sleep(100 * time.Millisecond)
	assert.Len(t, gh.Calls(), calls)
}

func TestUseToken_SignInAndOutDuringReads_AnswersOrRefuses(t *testing.T) {
	a := runApp(t)
	var readers sync.WaitGroup
	done := make(chan struct{})
	read := func(fn func()) {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					fn()
				}
			}
		})
	}
	oneOf := func(login string) {
		assert.Contains(t, []string{"", "me", "ann", "bob"}, login)
	}
	signedOut := func(err error) {
		if err != nil {
			assert.ErrorContains(t, err, "auth: not authenticated")
		}
	}
	read(func() {
		login, err := a.viewerLogin()
		oneOf(login)
		signedOut(err)
	})
	read(func() { oneOf(a.knownLogin()) })
	read(func() {
		_, err := a.PRStatuses(model.PRStatusQuery{PRs: prNumbers(1)})
		signedOut(err)
	})
	read(func() {
		signedOut(a.Reviews().With(model.PRID{Owner: "o", Repo: "r", Number: 1}, func(s *review.Session) error {
			_, err := s.LoadPR()
			return err
		}))
	})
	read(func() {
		state, err := a.GetAuthState()
		oneOf(state.Login)
		signedOut(err)
	})

	for range 50 {
		for _, token := range []string{"ann", "bob"} {
			tok := social.Token{Access: token}
			assert.NoError(t, models.SaveGitHubToken(a.ctx, a.user, &tok))
			assert.NoError(t, a.useToken(tok))
			assert.NoError(t, a.Logout())
		}
	}
	assert.Nil(t, a.github(), "no read signs the user back in after the last sign-out")
	close(done)
	readers.Wait()
}

func TestFinishDeviceFlow_AnotherAccount_DropsTheUnsentReview(t *testing.T) {
	a := runApp(t)
	id := model.PRID{Owner: "o", Repo: "r", Number: 1}
	require.NoError(t, a.finishDeviceFlow(social.Token{Access: "me"}))
	require.NoError(t, a.Reviews().With(id, func(s *review.Session) error {
		_, err := s.AddDraftComment(model.DraftCommentDTO{Path: "a.txt", Line: 1, Side: "RIGHT", Body: "A's words"})
		return err
	}))
	// A's token is revoked: GetAuthState answers "signed out", so the app shows its sign-in page.
	gh := &testgithub.PRs{}
	testgithub.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer me" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gh.ServeHTTP(w, r)
	}))
	st, err := a.GetAuthState()
	require.NoError(t, err)
	require.False(t, st.IsAuthenticated)
	require.NoError(t, a.finishDeviceFlow(social.Token{Access: "other"}))
	require.NoError(t, a.Reviews().With(id, func(s *review.Session) error {
		p, err := s.SyncPendingReview()
		assert.False(t, p.HasPending)
		return err
	}))
}

func TestFinishDeviceFlow_SameAccountAgain_KeepsTheUnsentReview(t *testing.T) {
	a := runApp(t)
	id := model.PRID{Owner: "o", Repo: "r", Number: 1}
	gh := &testgithub.PRs{}
	testgithub.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			_, _ = w.Write([]byte(`{"login":"me"}`))
			return
		}
		gh.ServeHTTP(w, r)
	}))
	require.NoError(t, a.finishDeviceFlow(social.Token{Access: "old"}))
	_, err := a.GetAuthState()
	require.NoError(t, err)
	draft := func(s *review.Session) error {
		_, err := s.AddDraftComment(model.DraftCommentDTO{Path: "a.txt", Line: 1, Side: "RIGHT", Body: "words"})
		return err
	}
	require.NoError(t, a.Reviews().With(id, draft))

	require.NoError(t, a.finishDeviceFlow(social.Token{Access: "new"}))

	require.NoError(t, a.Reviews().With(id, func(s *review.Session) error {
		p, err := s.SyncPendingReview()
		assert.Len(t, p.Comments, 1)
		return err
	}))
}

func TestRestore_SameTokenAgain_KeepsTheKnownLogin(t *testing.T) {
	a := runApp(t)
	testgithub.Serve(t, &testgithub.Talk{})
	require.NoError(t, a.finishDeviceFlow(social.Token{Access: "me"}))
	_, err := a.GetAuthState()
	require.NoError(t, err)

	a.clearToken()
	_, err = a.restore()

	require.NoError(t, err)
	assert.Equal(t, "me", a.knownLogin())
}

func TestFollowStored_SignInChangedByAnotherProcess_IsFollowed(t *testing.T) {
	a := runApp(t)
	testgithub.Serve(t, &testgithub.Talk{})
	store := func(token string) {
		var tok *social.Token
		if token != "" {
			tok = &social.Token{Access: token}
		}
		require.NoError(t, models.SaveGitHubToken(a.ctx, a.user, tok))
		require.NoError(t, a.followStored())
	}
	a.clearToken()
	store("ann")
	login, err := a.viewerLogin()
	require.NoError(t, err)
	assert.Equal(t, "ann", login)

	store("bob")
	login, err = a.viewerLogin()
	require.NoError(t, err)
	assert.Equal(t, "bob", login)

	store("")
	assert.Nil(t, a.github())
}

func TestFinishDeviceFlow_GitHubUnreachable_LeavesThePreviousAccount(t *testing.T) {
	a := runApp(t)
	talk := &testgithub.Talk{}
	testgithub.Serve(t, talk)
	require.NoError(t, a.finishDeviceFlow(social.Token{Access: "ann"}))
	talk.Break = func(*http.Request) (int, bool) { return http.StatusBadGateway, false }
	require.Error(t, a.finishDeviceFlow(social.Token{Access: "bob"}))
	assert.Nil(t, a.github(), "it must not go on as ann")

	talk.Break = nil
	state, err := a.GetAuthState()
	require.NoError(t, err)
	assert.Equal(t, "bob", state.Login)
}
