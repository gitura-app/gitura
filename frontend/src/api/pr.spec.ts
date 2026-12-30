import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type * as model from '@/types/model'
import type { ReviewTarget } from '@/types/pr'
import * as api from './pr'

const call = vi.hoisted(() => vi.fn(async (..._args: unknown[]) => undefined))
vi.mock('@/lib/platform/http', async (importOriginal) => ({ ...(await importOriginal<object>()), call }))

const pr = { owner: 'acme', repo: 'web', number: 7 }
const comment: model.DraftCommentDTO = { path: 'a.go', body: 'x', line: 1, side: 'RIGHT' }
const calls = () => call.mock.calls.map(([method, path]) => `${String(method)} ${String(path)}`)

async function onEither(target: ReviewTarget): Promise<void> {
  await api.GetPRFiles(target)
  await api.GetViewedFiles(target)
  await api.SetFileViewed(target, 'lib', 'a.go', false, true)
  await api.GetFileDiff(target, '', 'a b.go', false)
  await api.SyncPendingReview(target)
  await api.AddDraftComment(target, comment)
  await api.UpdateDraftComment(target, 2, 'x', 'y')
  await api.DeleteDraftComment(target, 2, 'x')
  await api.DiscardPendingReview(target)
}
const EITHER = [
  'GET files', 'GET files/viewed', 'POST files/viewed', 'GET files/diff?submodule=&path=a+b.go&pointer=false', 'POST review/sync',
  'POST review/drafts', 'PUT review/drafts/2', 'DELETE review/drafts/2', 'DELETE review',
]
const under = (root: string, routes: string[]) => routes.map((r) => r.replace(' ', ` ${root}/`))

describe('review routes', () => {
  beforeEach(() => call.mockClear())

  it('puts a call on a PR under that PR, and one on a checkout under its session', async () => {
    await onEither(pr)
    await onEither({ ...pr, number: 8 })
    await onEither({ local: 3, path: '/repo' })
    await onEither({ local: 4, path: '/repo' })
    expect(calls()).toEqual([...under('/prs/acme/web/7', EITHER), ...under('/prs/acme/web/8', EITHER), ...under('/local/3', EITHER), ...under('/local/4', EITHER)])
  })

  it('names the PR in every call only a PR has', async () => {
    await api.LoadPR(pr)
    await api.GetPROverview(pr, true)
    await api.GetPRTimeline(pr)
    await api.GetPRStack(pr)
    await api.MergePR(pr, 'squash', 'abc', false)
    await api.ClosePR(pr)
    await api.PostImmediateComment(pr, comment)
    await api.CommitSuggestion(pr, 5, 'body', 'msg')
    await api.GetFileAtHead(pr, '', 'a.go')
    await api.GetCommentThreads(pr, true)
    await api.ReloadReviewActivity(pr)
    await api.ReplyToComment(pr, 5, 'hi')
    await api.ResolveThread(pr, 5)
    await api.UnresolveThread(pr, 5)
    await api.UpdateBodyIfUnchanged(pr, 'review_comment', 5, 'a', 'b')
    await api.DeleteComment(pr, 'issue_comment', 5)
    await api.SubmoduleDrafts(pr, true)
    await api.SubmitReview(pr, { verdict: 'COMMENT', body: '' })
    expect(calls()).toEqual(under('/prs/acme/web/7', [
      'POST load', 'GET overview?include_resolved_reviews=true', 'GET timeline', 'GET stack', 'POST merge', 'POST close', 'POST comments',
      'POST comments/5/suggestion', 'GET files/head?submodule=&path=a.go', 'GET threads?include_resolved=true', 'POST threads/reload',
      'POST threads/5/replies', 'POST threads/5/resolve', 'POST threads/5/unresolve', 'PUT bodies/review_comment/5',
      'DELETE bodies/issue_comment/5', 'GET review/submodules?retry=true', 'POST review/submit',
    ]))
  })

  it('encodes the owner and repository, so neither can reach another route', async () => {
    await api.ClosePR({ owner: 'a/b', repo: 'c?d', number: 1 })
    expect(calls()).toEqual(['POST /prs/a%2Fb/c%3Fd/1/close'])
  })
})
