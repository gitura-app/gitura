import { call, seg } from '@/lib/platform/http'
import type * as model from '@/types/model'
import type { PRId, ReviewTarget } from '@/types/pr'

function query(params: Record<string, string | number | boolean>): string {
  return new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)])).toString()
}

/** The route tail of the review target names. */
function route(target: ReviewTarget, tail: string): string {
  return 'local' in target ? `/local/${target.local}/${tail}` : `/prs/${seg(target.owner)}/${seg(target.repo)}/${target.number}/${tail}`
}

/** The open pull requests involving the user; a failed search is reported in the result's error. */
export function ListOpenPRs(filters: model.PRListFilters): Promise<model.PRListResult> {
  return call('GET', `/prs?${query({ ...filters })}`)
}

/** Runs text as a GitHub pull request search; a failed search is reported in the result's error. */
export function SearchPRs(text: string): Promise<model.PRListResult> {
  return call('GET', `/prs/search?${query({ q: text })}`)
}

/**
 * The status of up to 100 pull requests, in their order, with nothing for one the user can't see. With watch, pr:updated
 * reports their changes for the next 10 minutes.
 */
export function PRStatuses(prs: PRId[], watch: boolean): Promise<model.PRStatusResult> {
  return call('POST', '/prs/status', { prs, heads: [], watch })
}

/** Fetches a pull request again from GitHub, for every later call on it. Progress comes as pr:load-progress. */
export function LoadPR(pr: PRId): Promise<model.PullRequestSummary> {
  return call('POST', route(pr, 'load'))
}

/** The PR's overview; reviews whose conversations are all resolved only with includeResolvedReviews. */
export function GetPROverview(pr: PRId, includeResolvedReviews: boolean): Promise<model.PROverviewDTO> {
  return call('GET', route(pr, `overview?${query({ include_resolved_reviews: includeResolvedReviews })}`))
}

/** The PR's commits, reviews and general comments. */
export function GetPRTimeline(pr: PRId): Promise<model.PRTimelineDTO> {
  return call('GET', route(pr, 'timeline'))
}

/** The PRs of the GitHub stack this one is in, bottom first; none outside a stack. */
export function GetPRStack(pr: PRId): Promise<model.StackedPR[]> {
  return call('GET', route(pr, 'stack'))
}

/** Commits the suggestion in review comment commentID to the PR branch; refused once the comment no longer reads body. */
export function CommitSuggestion(pr: PRId, commentID: number, body: string, commitMessage: string): Promise<model.SuggestionCommitResult> {
  return call('POST', route(pr, `comments/${commentID}/suggestion`), { body, commit_message: commitMessage })
}

/** Merges the PR with method "merge", "squash" or "rebase", at headSHA, the head on screen: a later one is refused. For a stacked PR, stack is what merges with it, itself included: refused if that changed. */
export function MergePR(pr: PRId, method: string, headSHA: string, stack: model.StackedPR[]): Promise<void> {
  return call('POST', route(pr, 'merge'), { method, head_sha: headSHA, stack })
}

/** Closes the PR without merging. */
export function ClosePR(pr: PRId): Promise<void> {
  return call('POST', route(pr, 'close'))
}

/** The files the review changes. */
export function GetPRFiles(target: ReviewTarget): Promise<model.PRFileDTO[]> {
  return call('GET', route(target, 'files'))
}

/** The review's viewed marks. */
export function GetViewedFiles(target: ReviewTarget): Promise<model.ViewedFilesDTO> {
  return call('GET', route(target, 'files/viewed'))
}

/** Marks a file viewed or not; true when its submodule's rows in GetPRFiles changed. */
export function SetFileViewed(target: ReviewTarget, submodule: string, path: string, pointer: boolean, viewed: boolean): Promise<boolean> {
  return call('POST', route(target, 'files/viewed'), { submodule, path, pointer, viewed })
}

/** A file's text at the PR's head, or at the commit its submodule is bumped to. */
export function GetFileAtHead(pr: PRId, submodule: string, path: string): Promise<string> {
  return call('GET', route(pr, `files/head?${query({ submodule, path })}`))
}

/** A file's parsed diff. */
export function GetFileDiff(target: ReviewTarget, submodule: string, path: string, pointer: boolean): Promise<model.ParsedDiffDTO> {
  return call('GET', route(target, `files/diff?${query({ submodule, path, pointer })}`))
}

/** The PR's review threads, resolved ones only with includeResolved. */
export function GetCommentThreads(pr: PRId, includeResolved: boolean): Promise<model.CommentThreadDTO[]> {
  return call('GET', route(pr, `threads?${query({ include_resolved: includeResolved })}`))
}

/** Fetches the PR's threads and reviews again and returns every thread. */
export function ReloadReviewActivity(pr: PRId): Promise<model.CommentThreadDTO[]> {
  return call('POST', route(pr, 'threads/reload'))
}

/** Replies to the thread whose root comment is threadRootID. */
export function ReplyToComment(pr: PRId, threadRootID: number, body: string): Promise<model.ReviewCommentDTO> {
  return call('POST', route(pr, `threads/${threadRootID}/replies`), { body })
}

/** Replaces the PR description or a comment body with next while GitHub still holds expected. */
export function UpdateBodyIfUnchanged(pr: PRId, kind: string, id: number, expected: string, next: string): Promise<string> {
  return call('PUT', route(pr, `bodies/${seg(kind)}/${id}`), { expected, next })
}

/** Deletes an issue or review comment. */
export function DeleteComment(pr: PRId, kind: string, id: number): Promise<void> {
  return call('DELETE', route(pr, `bodies/${seg(kind)}/${id}`))
}

/** Marks a thread resolved. */
export function ResolveThread(pr: PRId, threadRootID: number): Promise<void> {
  return call('POST', route(pr, `threads/${threadRootID}/resolve`))
}

/** Marks a thread unresolved. */
export function UnresolveThread(pr: PRId, threadRootID: number): Promise<void> {
  return call('POST', route(pr, `threads/${threadRootID}/unresolve`))
}

/** The user's pending review; a PR's is restored from GitHub. */
export function SyncPendingReview(target: ReviewTarget): Promise<model.PendingReviewDTO> {
  return call('POST', route(target, 'review/sync'))
}

/** Adds a comment to the pending review. */
export function AddDraftComment(target: ReviewTarget, comment: model.DraftCommentDTO): Promise<model.PendingReviewDTO> {
  return call('POST', route(target, 'review/drafts'), comment)
}

/** Replaces the body of the draft at index while it still reads expected. */
export function UpdateDraftComment(target: ReviewTarget, index: number, expected: string, body: string): Promise<model.PendingReviewDTO> {
  return call('PUT', route(target, `review/drafts/${index}`), { expected, body })
}

/** Removes the draft at index while it still reads expected. */
export function DeleteDraftComment(target: ReviewTarget, index: number, expected: string): Promise<model.PendingReviewDTO> {
  return call('DELETE', route(target, `review/drafts/${index}`), { expected })
}

/** Posts an inline comment at once, outside the pending review. */
export function PostImmediateComment(pr: PRId, comment: model.DraftCommentDTO): Promise<model.ReviewCommentDTO> {
  return call('POST', route(pr, 'comments'), comment)
}

/** Submits the pending review. */
export function SubmitReview(pr: PRId, req: model.ReviewSubmitRequest): Promise<model.ReviewSubmitResult> {
  return call('POST', route(pr, 'review/submit'), req)
}

/** Drops the pending review, a PR's on GitHub too. */
export function DiscardPendingReview(target: ReviewTarget): Promise<void> {
  return call('DELETE', route(target, 'review'))
}

/** Where each submodule's pending drafts can go; retry looks up a failed submodule PR again now. */
export function SubmoduleDrafts(pr: PRId, retry: boolean): Promise<model.SubmoduleDraftsDTO[]> {
  return call('GET', route(pr, `review/submodules?${query({ retry })}`))
}
