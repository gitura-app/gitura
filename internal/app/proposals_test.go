package app

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"go.laravel.com/db"
	gmodel "go.laravel.com/model"

	"app/internal/model"
	"app/internal/proposal"
	"app/internal/testgithub"
	"app/models"
)

var talkPR = model.PRID{Owner: "o", Repo: "r", Number: 1}

// talkApp returns an App signed in as "me" to a GitHub whose o/r#1 has one review thread, and that thread's ID.
func talkApp(t *testing.T) (*App, *testgithub.Talk, int64) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newTestApp(t, t.TempDir())
	a.openProposals(a.user)
	talk := &testgithub.Talk{}
	thread := talk.Say("ann", "Why?", 0)
	testgithub.Serve(t, talk)
	signInWithToken(t, a, "me")
	return a, talk, thread
}

func propose(t *testing.T, a *App, thread int64) string {
	t.Helper()
	rows, _, err := a.proposals.Propose(a.ctx, "Agent", talkPR, []model.ReplyDraft{{ThreadID: thread, Body: "draft"}})
	require.NoError(t, err)
	return rows[0].ID
}

func isReply(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls/1/comments")
}

func TestPostProposal_EditedByTheUser_PostsTheirTextAndResolves(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)

	out, err := a.PostProposal(id, "my words", true)

	require.NoError(t, err)
	assert.Empty(t, out.Warning)
	assert.Equal(t, proposal.StatusPosted, out.Proposal.Status)
	assert.Contains(t, out.Proposal.URL, "#discussion_r2")
	comments := talk.Comments()
	require.Len(t, comments, 2)
	assert.Equal(t, []string{"me", "my words"}, []string{comments[1].Author, comments[1].Body})
	assert.True(t, talk.Resolved(thread))
	_, err = a.PostProposal(id, "again", false)
	assert.ErrorContains(t, err, "conflict:")
	assert.Len(t, talk.Comments(), 2)
}

func TestPostProposal_PressedTwiceAtOnce_PostsOnce(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() { _, errs[i] = a.PostProposal(id, "draft", false) })
	}
	wg.Wait()

	assert.Len(t, talk.Comments(), 2)
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		assert.ErrorContains(t, err, "conflict:")
	}
	assert.Equal(t, 1, ok)
}

func TestPostProposal_GitHubRefuses_OpensItAgainWithTheReason(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)
	refuse := true
	talk.Break = func(r *http.Request) (int, bool) {
		if refuse && isReply(r) {
			return http.StatusForbidden, false
		}
		return 0, false
	}

	_, err := a.PostProposal(id, "draft", false)

	require.ErrorContains(t, err, "github:")
	p, err := a.proposals.Get(a.ctx, id)
	require.NoError(t, err)
	assert.Equal(t, proposal.StatusOpen, p.Status)
	assert.Contains(t, p.Error, "Forbidden")
	refuse = false
	_, err = a.PostProposal(id, "draft", false)
	require.NoError(t, err)
	assert.Len(t, talk.Comments(), 2)
}

// postLosingAnswer posts body for proposal id to a GitHub that takes the reply, loses its answer, and then can't list
// the comments either.
func postLosingAnswer(t *testing.T, a *App, talk *testgithub.Talk, id, body string) {
	t.Helper()
	talk.Break = func(r *http.Request) (int, bool) {
		if strings.HasSuffix(r.URL.Path, "/pulls/1/comments") {
			return http.StatusBadGateway, isReply(r)
		}
		return 0, false
	}
	defer func() { talk.Break = nil }()
	_, err := a.PostProposal(id, body, false)
	require.Error(t, err)
	require.Len(t, talk.Comments(), 2, "GitHub took the reply though its answer was lost")
}

func TestPostProposal_AnswerLostThenRetriedWithOtherText_UpdatesTheReplyItLeft(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)
	postLosingAnswer(t, a, talk, id, "first words")

	out, err := a.PostProposal(id, "better words", false)

	require.NoError(t, err)
	assert.Equal(t, proposal.StatusPosted, out.Proposal.Status)
	comments := talk.Comments()
	require.Len(t, comments, 2, "the retry must not post a second reply")
	assert.Equal(t, "better words", comments[1].Body)
}

func TestPostProposal_EditedRetryLosesItsAnswerToo_LeavesOneReply(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)
	postLosingAnswer(t, a, talk, id, "first words")

	talk.Break = func(r *http.Request) (int, bool) {
		if r.Method == http.MethodPatch {
			return http.StatusBadGateway, true
		}
		return 0, false
	}
	_, err := a.PostProposal(id, "better words", false)
	require.Error(t, err)
	require.Equal(t, "better words", talk.Comments()[1].Body, "GitHub took the edit though its answer was lost")
	// The edit came long after the reply, whose creation then predates the attempt that gave it its text.
	_, err = gmodel.Query[models.ReplyAttempt]().WhereEq("body", "better words").
		Update(a.ctx, db.Values{"started_at": time.Now().Add(5 * time.Minute)})
	require.NoError(t, err)

	talk.Break = nil
	out, err := a.PostProposal(id, "better words", false)

	require.NoError(t, err)
	assert.Equal(t, proposal.StatusPosted, out.Proposal.Status)
	assert.Len(t, talk.Comments(), 2, "the retry must not post a second reply")
}

func TestPostProposal_WithdrawnAndProposedAgain_LeavesOneReply(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)
	postLosingAnswer(t, a, talk, id, "Fixed")
	require.NoError(t, a.proposals.Withdraw(a.ctx, id))

	_, err := a.PostProposal(propose(t, a, thread), "Fixed", false)

	require.NoError(t, err)
	assert.Len(t, talk.Comments(), 2, "the new proposal must find the reply the first one left")
}

func TestPostProposal_ResolvingFails_IsPostedWithAWarning(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)
	talk.Break = func(r *http.Request) (int, bool) {
		replied := len(talk.Comments()) == 2
		if replied && r.URL.Path == "/graphql" {
			return http.StatusBadGateway, false
		}
		return 0, false
	}

	out, err := a.PostProposal(id, "draft", true)

	require.NoError(t, err)
	assert.NotEmpty(t, out.Warning)
	assert.Equal(t, proposal.StatusPosted, out.Proposal.Status)
	assert.False(t, talk.Resolved(thread))
}

func TestPostProposal_ThreadGone_StaysOpen(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread+100)

	_, err := a.PostProposal(id, "draft", false)

	assert.ErrorContains(t, err, "notfound:")
	assert.Len(t, talk.Comments(), 1)
	require.NoError(t, a.DiscardProposal(id))
	left, err := a.ListProposals(&talkPR, proposal.StatusOpen)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestNoticeClicked_Proposal_OpensThePullRequest(t *testing.T) {
	a := New("")
	a.noticeClicked(notifications.NotificationResult{Response: notifications.NotificationResponse{
		ActionIdentifier: notifications.DefaultActionIdentifier,
		UserInfo:         map[string]any{noticeKindKey: model.NoticeProposal, noticeIDKey: "o/r#12"},
	}})
	assert.Equal(t, &launchTarget{repo: "o/r", ref: "12", proposals: true}, a.launch.Load())
}

func TestPostProposal_EarlierReplyOfADiscardedProposal_IsLeftAlone(t *testing.T) {
	a, talk, thread := talkApp(t)
	first := propose(t, a, thread)
	postLosingAnswer(t, a, talk, first, "fixed in abc")
	require.NoError(t, a.DiscardProposal(first))

	_, err := a.PostProposal(propose(t, a, thread), "also added a test", false)

	require.NoError(t, err)
	comments := talk.Comments()
	require.Len(t, comments, 3)
	assert.Equal(t, "fixed in abc", comments[1].Body)
	assert.Equal(t, "also added a test", comments[2].Body)
}

func TestPostProposal_LostAnswerListedLate_IsFoundByTheRetry(t *testing.T) {
	a, talk, thread := talkApp(t)
	id := propose(t, a, thread)
	talk.Break = func(r *http.Request) (int, bool) {
		if isReply(r) {
			return http.StatusBadGateway, false
		}
		return 0, false
	}
	_, err := a.PostProposal(id, "words", false)
	require.Error(t, err)
	talk.Break = nil
	talk.Say("me", "words", thread)

	_, err = a.PostProposal(id, "words", false)

	require.NoError(t, err)
	assert.Len(t, talk.Comments(), 2, "GitHub created the first one after the lookup")
}

func TestListProposals_AnotherGitHubAccount_DoesNotSeeThem(t *testing.T) {
	a, talk, thread := talkApp(t)
	a.proposals.Account = a.knownLogin
	_, err := a.ListProposals(nil, "")
	require.NoError(t, err)
	id := propose(t, a, thread)

	signInWithToken(t, a, "other")
	list, err := a.ListProposals(nil, "")
	require.NoError(t, err)
	assert.Empty(t, list)
	_, err = a.PostProposal(id, "not mine", false)
	require.ErrorContains(t, err, "notfound:")
	assert.Len(t, talk.Comments(), 1)
	assert.NotEqual(t, id, propose(t, a, thread), "each account has its own on a thread")

	signInWithToken(t, a, "me")
	list, err = a.ListProposals(nil, "")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, id, list[0].ID)
}
