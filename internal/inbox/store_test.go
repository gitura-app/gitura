package inbox

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"app/internal/model"
	"app/internal/testdb"
)

// testCtxs holds each test's context, which carries its store's database.
var testCtxs sync.Map

// testCtx returns the context of t's store.
func testCtx(t *testing.T) context.Context {
	ctx, ok := testCtxs.Load(t)
	require.True(t, ok, "newTestStore not called")
	return ctx.(context.Context)
}

// newTestStore returns a store over a fresh database whose clock moves one second per stamp, so
// timestamps differ and sort.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	ctx, user := testdb.Context(t)
	testCtxs.Store(t, ctx)
	t.Cleanup(func() { testCtxs.Delete(t) })
	s := NewStore(user)
	var mu sync.Mutex
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(time.Second)
		return clock
	}
	return s
}

func post(key, title string) model.InboxPost {
	return model.InboxPost{
		Key: key, Source: "Support sweep", Title: title, BodyMD: "Draft reply.",
		Actions: []model.InboxAction{{ID: "send", Label: "Send", Message: "Send the draft as written", Style: "primary"}, {ID: "skip", Label: "Skip"}},
	}
}

func mustPost(t *testing.T, s *Store, p model.InboxPost) model.InboxItem {
	t.Helper()
	it, _, err := s.Post(testCtx(t), p)
	require.NoError(t, err)
	return it
}

func kinds(it model.InboxItem) []string {
	out := make([]string, len(it.Events))
	for i, e := range it.Events {
		out[i] = e.Kind
	}
	return out
}

func last(it model.InboxItem) model.InboxEvent {
	return it.Events[len(it.Events)-1]
}

func TestStorePost_NewItem_IsOpenWithPostedEvent(t *testing.T) {
	s := newTestStore(t)
	it, seq, err := s.Post(testCtx(t), post("k1", "Reply to #1"))
	require.NoError(t, err)
	assert.NotEmpty(t, it.ID)
	assert.Equal(t, StatusOpen, it.Status)
	assert.Equal(t, []string{KindPosted}, kinds(it))
	assert.Equal(t, it.Events[0].Seq, seq)
}

func TestStorePost_Defaults_AllowReplyDefaultStyleAndEmptySlices(t *testing.T) {
	s := newTestStore(t)
	it := mustPost(t, s, model.InboxPost{Source: " S ", Title: " T ", Actions: []model.InboxAction{{ID: "a", Label: "A"}}})
	assert.True(t, it.AllowReply)
	assert.Equal(t, "S", it.Source)
	assert.Equal(t, "T", it.Title)
	assert.Equal(t, "default", it.Actions[0].Style)
	assert.NotNil(t, it.Links)
	assert.Empty(t, it.Links)
	assert.Nil(t, it.ReplyCommand)

	bare := mustPost(t, s, model.InboxPost{Source: "S", Title: "T"})
	assert.NotNil(t, bare.Actions)
	assert.Empty(t, bare.Actions)
}

func TestStorePost_SameKeyNotDone_UpdatesInPlace(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	first := mustPost(t, s, post("k1", "Old title"))
	_, err := s.Respond(ctx, first.ID, "skip", "")
	require.NoError(t, err)

	p := post("k1", "New title")
	p.BodyMD = "New body."
	p.Actions = []model.InboxAction{{ID: "ok", Label: "OK"}}
	second, seq, err := s.Post(ctx, p)
	require.NoError(t, err)

	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, "New title", second.Title)
	assert.Equal(t, "New body.", second.BodyMD)
	assert.Equal(t, []model.InboxAction{{ID: "ok", Label: "OK", Style: "default"}}, second.Actions)
	assert.Equal(t, StatusOpen, second.Status)
	assert.Greater(t, second.CreatedAt, first.CreatedAt)
	assert.Equal(t, KindReposted, last(second).Kind)
	assert.Equal(t, last(second).Seq, seq)

	items, err := s.List(ctx, ListFilter{})
	require.NoError(t, err)
	assert.Len(t, items, 1)
}

func TestStorePost_SameKeyAfterDone_CreatesNewItem(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	first := mustPost(t, s, post("k1", "One"))
	_, err := s.Close(ctx, "k1", "")
	require.NoError(t, err)

	second := mustPost(t, s, post("k1", "Two"))
	assert.NotEqual(t, first.ID, second.ID)
	assert.Equal(t, []string{KindPosted}, kinds(second))
	items, err := s.List(ctx, ListFilter{})
	require.NoError(t, err)
	assert.Len(t, items, 2)
}

func TestStorePost_KeysDifferingInCase_StaySeparate(t *testing.T) {
	s := newTestStore(t)
	a := mustPost(t, s, post("Deploy", "Upper"))
	b := mustPost(t, s, post("deploy", "Lower"))
	assert.NotEqual(t, a.ID, b.ID)
}

func TestStorePost_NoKey_NeverMerges(t *testing.T) {
	s := newTestStore(t)
	a := mustPost(t, s, post("", "Same"))
	b := mustPost(t, s, post("", "Same"))
	assert.NotEqual(t, a.ID, b.ID)
}

func TestStorePost_InvalidInput_ReturnsValidationError(t *testing.T) {
	cmd := func(argv []string, cwd string) func(*model.InboxPost) {
		return func(p *model.InboxPost) { p.ReplyCommand = &model.InboxReplyCommand{Argv: argv, Cwd: cwd} }
	}
	session := func(s model.InboxSession) func(*model.InboxPost) {
		return func(p *model.InboxPost) { p.Session = &s }
	}
	for name, mutate := range map[string]func(*model.InboxPost){
		"no source":         func(p *model.InboxPost) { p.Source = "  " },
		"no title":          func(p *model.InboxPost) { p.Title = "" },
		"javascript link":   func(p *model.InboxPost) { p.Links = []model.InboxLink{{Label: "x", URL: "javascript:alert(1)"}} },
		"file link":         func(p *model.InboxPost) { p.Links = []model.InboxLink{{Label: "x", URL: "file:///etc/passwd"}} },
		"link no label":     func(p *model.InboxPost) { p.Links = []model.InboxLink{{URL: "https://example.com"}} },
		"duplicate action":  func(p *model.InboxPost) { p.Actions = append(p.Actions, model.InboxAction{ID: "send", Label: "Again"}) },
		"bad action id":     func(p *model.InboxPost) { p.Actions = []model.InboxAction{{ID: "has space", Label: "x"}} },
		"action no label":   func(p *model.InboxPost) { p.Actions = []model.InboxAction{{ID: "a"}} },
		"bad style":         func(p *model.InboxPost) { p.Actions[0].Style = "loud" },
		"title too long":    func(p *model.InboxPost) { p.Title = strings.Repeat("x", maxLine+1) },
		"relative cwd":      cmd([]string{"cat"}, "rel/dir"),
		"empty argv":        cmd(nil, ""),
		"empty program":     cmd([]string{""}, ""),
		"too many argv":     cmd(slices.Repeat([]string{"x"}, maxArgv+1), ""),
		"too many actions":  func(p *model.InboxPost) { p.Actions = make([]model.InboxAction, maxActions+1) },
		"too many links":    func(p *model.InboxPost) { p.Links = make([]model.InboxLink, maxLinks+1) },
		"body too long":     func(p *model.InboxPost) { p.BodyMD = strings.Repeat("x", maxMarkdown+1) },
		"argv entry length": cmd([]string{"cat", strings.Repeat("x", 4097)}, ""),
		"repo no owner":     func(p *model.InboxPost) { p.Repo = "api" },
		"repo empty name":   func(p *model.InboxPost) { p.Repo = "acme/" },
		"repo two slashes":  func(p *model.InboxPost) { p.Repo = "acme/api/pulls" },
		"repo URL":          func(p *model.InboxPost) { p.Repo = "https://github.com/acme/api" },
		"repo bad char":     func(p *model.InboxPost) { p.Repo = "acme/my api" },
		"repo dots":         func(p *model.InboxPost) { p.Repo = "acme/.." },
		"repo owner length": func(p *model.InboxPost) { p.Repo = strings.Repeat("a", 40) + "/api" },
		"repo name length":  func(p *model.InboxPost) { p.Repo = "acme/" + strings.Repeat("a", 101) },
		"session no app":    session(model.InboxSession{ID: "1"}),
		"session bad app":   session(model.InboxSession{App: "t 3", ID: "1"}),
		"session long app":  session(model.InboxSession{App: strings.Repeat("a", 65), ID: "1"}),
		"session no id":     session(model.InboxSession{App: "t3", ID: "  "}),
		"session two lines": session(model.InboxSession{App: "t3", ID: "a\nb"}),
		"session long id":   session(model.InboxSession{App: "t3", ID: strings.Repeat("a", 301)}),
		"session id utf-8":  session(model.InboxSession{App: "t3", ID: "a\xff"}),
		"session js url":    session(model.InboxSession{App: "t3", ID: "1", URL: "javascript:alert(1)"}),
		"session app url":   session(model.InboxSession{App: "t3", ID: "1", URL: "t3://thread/1"}),
		"session no host":   session(model.InboxSession{App: "t3", ID: "1", URL: "https:///thread/1"}),
		"session long url":  session(model.InboxSession{App: "t3", ID: "1", URL: "https://t3.example/" + strings.Repeat("a", maxURL)}),
		"link too long": func(p *model.InboxPost) {
			p.Links = []model.InboxLink{{Label: "x", URL: "https://example.com/" + strings.Repeat("a", maxURL)}}
		},
		"invalid utf-8": func(p *model.InboxPost) { p.BodyMD = "ok \xff" },
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestStore(t)
			p := post("k", "T")
			mutate(&p)
			_, _, err := s.Post(testCtx(t), p)
			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), "validation:"), err.Error())
		})
	}
}

func TestStorePost_RepoAndSession_AreTrimmedAndStored(t *testing.T) {
	s := newTestStore(t)
	p := post("k", "T")
	p.Repo = " Octocat_acme/api.v2-x \n"
	p.Session = &model.InboxSession{App: " t3 ", ID: " thr 1/é ", URL: " https://t3.example/thr_1?a=b#c "}
	it := mustPost(t, s, p)
	assert.Equal(t, "Octocat_acme/api.v2-x", it.Repo)
	assert.Equal(t, &model.InboxSession{App: "t3", ID: "thr 1/é", URL: "https://t3.example/thr_1?a=b#c"}, it.Session)

	items, err := s.List(testCtx(t), ListFilter{})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, it.Repo, items[0].Repo)
	assert.Equal(t, it.Session, items[0].Session)
}

func TestStorePost_SameKeyWithOtherOrigin_ReplacesThenClearsIt(t *testing.T) {
	s := newTestStore(t)
	first := mustPost(t, s, post("k", "T"))
	assert.Empty(t, first.Repo)
	assert.Nil(t, first.Session)

	p := post("k", "T")
	p.Repo, p.Session = "acme/api", &model.InboxSession{App: "pi", ID: "s1", URL: "https://pi.example/s1"}
	mustPost(t, s, p)
	p.Repo, p.Session = "acme/web", &model.InboxSession{App: "claude", ID: "s2"}
	replaced := mustPost(t, s, p)
	assert.Equal(t, first.ID, replaced.ID)
	assert.Equal(t, "acme/web", replaced.Repo)
	assert.Equal(t, p.Session, replaced.Session)

	cleared := mustPost(t, s, post("k", "T"))
	assert.Equal(t, first.ID, cleared.ID)
	assert.Empty(t, cleared.Repo)
	assert.Nil(t, cleared.Session)
}

func TestStorePost_ValidReplyCommand_IsStored(t *testing.T) {
	s := newTestStore(t)
	p := post("", "T")
	p.ReplyCommand = &model.InboxReplyCommand{Argv: []string{"t3", "send", "-"}, Cwd: "/tmp"}
	p.Links = []model.InboxLink{{Label: "Ticket", URL: "https://example.com/t/1"}}
	it := mustPost(t, s, p)
	assert.Equal(t, p.ReplyCommand, it.ReplyCommand)
	assert.Equal(t, p.Links, it.Links)
}

func TestStoreRespond_ActionTextOrBoth_LogsResponse(t *testing.T) {
	for _, tc := range []struct{ name, action, text, label string }{
		{"action only", "send", "", "Send"},
		{"text only", "", "Change the greeting", ""},
		{"both", "skip", "Not now", "Skip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStore(t)
			it := mustPost(t, s, post("k", "T"))
			r, err := s.Respond(testCtx(t), it.ID, tc.action, "  "+tc.text+"  ")
			require.NoError(t, err)
			assert.Nil(t, r.Command)
			assert.Equal(t, StatusActioned, r.Item.Status)
			e := last(r.Item)
			assert.Equal(t, KindResponse, e.Kind)
			assert.Equal(t, r.Seq, e.Seq)
			assert.Equal(t, tc.action, e.ActionID)
			assert.Equal(t, tc.label, e.ActionLabel)
			assert.Equal(t, tc.text, e.Text)
			assert.Equal(t, r.Message, e.Message)
		})
	}
}

func TestStoreRespond_InvalidResponse_ReturnsValidationError(t *testing.T) {
	no := false
	for _, tc := range []struct {
		name, action, text string
		prep               func(*testing.T, *Store, string)
		allowReply         *bool
	}{
		{name: "unknown action", action: "nope"},
		{name: "text when no reply", text: "hi", allowReply: &no},
		{name: "nothing given", text: "   "},
		{name: "item done", action: "send", prep: func(t *testing.T, s *Store, id string) { require.NoError(t, s.Dismiss(testCtx(t), id)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStore(t)
			p := post("k", "T")
			p.AllowReply = tc.allowReply
			it := mustPost(t, s, p)
			if tc.prep != nil {
				tc.prep(t, s, it.ID)
			}
			_, err := s.Respond(testCtx(t), it.ID, tc.action, tc.text)
			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), "validation:"), err.Error())
		})
	}
}

func TestStoreRespond_UnknownItem_ReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Respond(testCtx(t), "nope", "send", "")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStoreRespond_DoneOnResponse_MarksDone(t *testing.T) {
	s := newTestStore(t)
	p := post("k", "T")
	p.DoneOnResponse = true
	it := mustPost(t, s, p)
	r, err := s.Respond(testCtx(t), it.ID, "send", "")
	require.NoError(t, err)
	assert.Equal(t, StatusDone, r.Item.Status)
}

func withCommand(p model.InboxPost) model.InboxPost {
	p.ReplyCommand = &model.InboxReplyCommand{Argv: []string{"cat"}}
	return p
}

func respondWithCommand(t *testing.T, s *Store, p model.InboxPost) Response {
	t.Helper()
	it := mustPost(t, s, withCommand(p))
	r, err := s.Respond(testCtx(t), it.ID, "send", "")
	require.NoError(t, err)
	require.NotNil(t, r.Command)
	assert.Equal(t, StatusOpen, r.Item.Status)
	return r
}

func TestStoreRecordCommand_Success_MovesToActionedOrDone(t *testing.T) {
	for _, done := range []bool{false, true} {
		s := newTestStore(t)
		p := post("k", "T")
		p.DoneOnResponse = done
		r := respondWithCommand(t, s, p)
		require.NoError(t, s.RecordCommand(testCtx(t), r.Item.ID, model.RunResult{Stdout: "ok"}))
		it, err := s.Get(testCtx(t), r.Item.ID)
		require.NoError(t, err)
		want := StatusActioned
		if done {
			want = StatusDone
		}
		assert.Equal(t, want, it.Status)
		assert.Equal(t, KindCommand, last(it).Kind)
		assert.Empty(t, last(it).Error)
	}
}

func TestStoreRecordCommand_Failure_StaysOpenWithError(t *testing.T) {
	long := strings.Repeat("a", 500) + strings.Repeat("z", maxErrorBytes)
	for _, tc := range []struct {
		name   string
		result model.RunResult
		want   string
	}{
		{"stderr", model.RunResult{ExitCode: 2, Stderr: "  boom\n"}, "boom"},
		{"stderr tail", model.RunResult{ExitCode: 1, Stderr: long}, "…" + strings.Repeat("z", maxErrorBytes)},
		{"no stderr", model.RunResult{ExitCode: 7}, "The command exited with code 7."},
		{"cancelled", model.RunResult{ExitCode: -1, Cancelled: true, Stderr: "killed"}, "The command was stopped."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStore(t)
			r := respondWithCommand(t, s, post("k", "T"))
			require.NoError(t, s.RecordCommand(testCtx(t), r.Item.ID, tc.result))
			it, err := s.Get(testCtx(t), r.Item.ID)
			require.NoError(t, err)
			assert.Equal(t, StatusOpen, it.Status)
			assert.Equal(t, tc.want, last(it).Error)
			assert.Equal(t, tc.result.ExitCode, last(it).ExitCode)
		})
	}
}

func TestStoreRecordCommand_DismissedMeanwhile_StaysDone(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	r := respondWithCommand(t, s, post("k", "T"))
	require.NoError(t, s.Dismiss(ctx, r.Item.ID))
	require.NoError(t, s.RecordCommand(ctx, r.Item.ID, model.RunResult{}))
	it, err := s.Get(ctx, r.Item.ID)
	require.NoError(t, err)
	assert.Equal(t, StatusDone, it.Status)
	assert.Equal(t, KindCommand, last(it).Kind)
}

func TestStoreRecordCommand_UnknownItem_ReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	assert.ErrorIs(t, s.RecordCommand(testCtx(t), "nope", model.RunResult{}), ErrNotFound)
}

func TestStoreClose_ByIDOrKey_MarksDoneWithNote(t *testing.T) {
	for _, byKey := range []bool{false, true} {
		s := newTestStore(t)
		it := mustPost(t, s, post("k1", "T"))
		ref := it.ID
		if byKey {
			ref = "k1"
		}
		closed, err := s.Close(testCtx(t), " "+ref+" ", " Sent it ")
		require.NoError(t, err)
		assert.Equal(t, it.ID, closed.ID)
		assert.Equal(t, StatusDone, closed.Status)
		assert.Equal(t, KindClosed, last(closed).Kind)
		assert.Equal(t, "Sent it", last(closed).Text)
	}
}

func TestStoreClose_KeyWithSeveralItems_PrefersLiveThenLatest(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	old := mustPost(t, s, post("k1", "Old"))
	_, err := s.Close(ctx, old.ID, "")
	require.NoError(t, err)
	live := mustPost(t, s, post("k1", "Live"))

	closed, err := s.Close(ctx, "k1", "")
	require.NoError(t, err)
	assert.Equal(t, live.ID, closed.ID)

	newest := mustPost(t, s, post("k1", "Newest"))
	require.NoError(t, s.Dismiss(ctx, newest.ID))
	again, err := s.Close(ctx, "k1", "")
	require.NoError(t, err)
	assert.Equal(t, newest.ID, again.ID)
	assert.Equal(t, KindDismissed, last(again).Kind)
}

func TestStoreClose_AlreadyDone_IsNoOp(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	it := mustPost(t, s, post("k1", "T"))
	first, err := s.Close(ctx, it.ID, "one")
	require.NoError(t, err)
	second, err := s.Close(ctx, it.ID, "two")
	require.NoError(t, err)
	assert.Equal(t, first.Events, second.Events)
	assert.Equal(t, StatusDone, second.Status)
}

func TestStoreClose_UnknownOrEmptyRef_ReturnsError(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Close(testCtx(t), "nope", "")
	require.ErrorIs(t, err, ErrNotFound)
	assert.True(t, strings.HasPrefix(err.Error(), "notfound:"), err.Error())
	_, err = s.Close(testCtx(t), " ", "")
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "validation:"), err.Error())
}

func TestStoreDismiss_OpenItem_MarksDoneOnce(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	it := mustPost(t, s, post("k1", "T"))
	require.NoError(t, s.Dismiss(ctx, it.ID))
	require.NoError(t, s.Dismiss(ctx, it.ID))
	got, err := s.Get(ctx, it.ID)
	require.NoError(t, err)
	assert.Equal(t, StatusDone, got.Status)
	assert.Equal(t, []string{KindPosted, KindDismissed}, kinds(got))
	assert.ErrorIs(t, s.Dismiss(ctx, "nope"), ErrNotFound)
}

func TestStoreGet_UnknownItem_ReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Get(testCtx(t), "nope")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestStoreList_Filters_ReturnsNewestPostFirst(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	a := mustPost(t, s, post("a", "A"))
	b := mustPost(t, s, post("b", "B"))
	other := post("c", "C")
	other.Source = "Nightly"
	c := mustPost(t, s, other)
	require.NoError(t, s.Dismiss(ctx, b.ID))
	mustPost(t, s, post("a", "A again"))

	ids := func(status, source string) []string {
		items, err := s.List(ctx, ListFilter{Status: status, Source: source})
		require.NoError(t, err)
		out := []string{}
		for _, it := range items {
			out = append(out, it.ID)
		}
		return out
	}
	assert.Equal(t, []string{a.ID, c.ID, b.ID}, ids("", ""))
	assert.Equal(t, []string{a.ID, c.ID}, ids(StatusOpen, ""))
	assert.Equal(t, []string{b.ID}, ids(StatusDone, ""))
	assert.Equal(t, []string{c.ID}, ids("", "Nightly"))
	assert.Equal(t, []string{}, ids(StatusActioned, ""))

	_, err := s.List(ctx, ListFilter{Status: "closed"})
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "validation:"), err.Error())
}

func TestStoreList_RepoFilter_IgnoresCase(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	mustPost(t, s, post("none", "None"))
	for _, repo := range []string{"Acme/API", "acme/api-docs"} {
		p := post(repo, repo)
		p.Repo = repo
		mustPost(t, s, p)
	}
	for _, repo := range []string{"Acme/API", "acme/api", " ACME/api "} {
		items, err := s.List(ctx, ListFilter{Repo: repo})
		require.NoError(t, err)
		require.Len(t, items, 1, repo)
		assert.Equal(t, "Acme/API", items[0].Repo, "the posted case is kept")
	}
	items, err := s.List(ctx, ListFilter{Repo: "acme/api", Status: StatusDone})
	require.NoError(t, err)
	assert.Empty(t, items)

	_, err = s.List(ctx, ListFilter{Repo: "api"})
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "validation:"), err.Error())
}

func TestStoreCountOpen_MixedStatuses_CountsOnlyOpen(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	mustPost(t, s, post("a", "A"))
	b := mustPost(t, s, post("b", "B"))
	c := mustPost(t, s, post("c", "C"))
	_, err := s.Respond(ctx, b.ID, "send", "")
	require.NoError(t, err)
	require.NoError(t, s.Dismiss(ctx, c.ID))
	n, err := s.CountOpen(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
}

func TestStoreOnChange_Post_ReportsAddAndItem(t *testing.T) {
	s := newTestStore(t)
	var got []string
	s.OnChange = func(id string) { got = append(got, id) }
	it := mustPost(t, s, post("k", "T"))
	mustPost(t, s, post("k", "T2"))
	assert.Equal(t, []string{"", it.ID, it.ID}, got)
}

func TestStoreWait_EventsAfterSeq_ReturnsThem(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	_, seq, err := s.Post(ctx, post("a", "A"))
	require.NoError(t, err)
	b, seq2, err := s.Post(ctx, post("b", "B"))
	require.NoError(t, err)
	events, lastSeq, err := s.Wait(ctx, seq, time.Second, nil)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, b.ID, events[0].ItemID)
	assert.Equal(t, seq2, lastSeq)
}

func TestStoreWait_PostFromAnotherGoroutine_Wakes(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	done := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _, err := s.Post(ctx, post("a", "A"))
		done <- err
	}()
	start := time.Now()
	events, _, err := s.Wait(ctx, 0, 10*time.Second, nil)
	require.NoError(t, err)
	require.NoError(t, <-done)
	require.Len(t, events, 1)
	assert.Equal(t, KindPosted, events[0].Kind)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestStoreWait_MatchFilter_SkipsOthersAndAdvancesSeq(t *testing.T) {
	s := newTestStore(t)
	ctx := testCtx(t)
	_, seq, err := s.Post(ctx, post("a", "A"))
	require.NoError(t, err)
	events, lastSeq, err := s.Wait(ctx, 0, 20*time.Millisecond, func(e model.InboxEvent) bool { return e.ItemID == "other" })
	require.NoError(t, err)
	assert.Empty(t, events)
	assert.NotNil(t, events)
	assert.Equal(t, seq, lastSeq)
}

func TestStoreWait_Timeout_ReturnsEmpty(t *testing.T) {
	s := newTestStore(t)
	events, lastSeq, err := s.Wait(testCtx(t), 0, 20*time.Millisecond, nil)
	require.NoError(t, err)
	assert.Empty(t, events)
	assert.Zero(t, lastSeq)
}

func TestStoreWait_CancelledContext_ReturnsError(t *testing.T) {
	s := newTestStore(t)
	ctx, cancel := context.WithCancel(testCtx(t))
	cancel()
	_, _, err := s.Wait(ctx, 0, time.Minute, nil)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestMessage_ActionAndReply_IncludesEverything(t *testing.T) {
	it := model.InboxItem{ID: "id-1", Key: "support:1", Source: "Sweep", Title: "Reply?"}
	msg := Message(it, &model.InboxAction{ID: "send", Label: "Send", Message: "Send the draft"}, "Fix the typo")
	for _, want := range []string{"Item: id-1\n", "Key: support:1\n", "Source: Sweep\n", "Title: Reply?\n", "Action: Send (send)\n", "Send the draft\n", "Reply from the user:\nFix the typo\n"} {
		assert.Contains(t, msg, want)
	}
}

func TestMessage_NoKeyNoAction_OmitsThem(t *testing.T) {
	msg := Message(model.InboxItem{ID: "id-1", Source: "S", Title: "T"}, nil, "hi")
	assert.NotContains(t, msg, "Key:")
	assert.NotContains(t, msg, "Action:")
	assert.Contains(t, msg, "Reply from the user:\nhi\n")
}
