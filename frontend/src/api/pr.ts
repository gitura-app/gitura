import { call, seg } from '@/lib/platform/http'
import type * as model from '@/types/model'

function query(params: Record<string, string | number | boolean>): string {
  return new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)])).toString()
}

/** The open pull requests involving the user; a failed search is reported in the result's error. */
export function ListOpenPRs(filters: model.PRListFilters): Promise<model.PRListResult> {
  return call('GET', `/prs?${query({ ...filters })}`)
}

/** Runs text as a GitHub pull request search; a failed search is reported in the result's error. */
export function SearchPRs(text: string): Promise<model.PRListResult> {
  return call('GET', `/prs/search?${query({ q: text })}`)
}

/** Fetches a pull request and makes it the one the other calls here act on. Progress comes as pr:load-progress. */
export function LoadPR(owner: string, repo: string, number: number): Promise<model.PullRequestSummary> {
  return call('POST', `/prs/${seg(owner)}/${seg(repo)}/${number}/load`)
}

/** The loaded PR's overview; reviews whose conversations are all resolved only with includeResolvedReviews. */
export function GetPROverview(includeResolvedReviews: boolean): Promise<model.PROverviewDTO> {
  return call('GET', `/pr/overview?${query({ include_resolved_reviews: includeResolvedReviews })}`)
}

/** The loaded PR's commits, reviews and general comments. */
export function GetPRTimeline(): Promise<model.PRTimelineDTO> {
  return call('GET', '/pr/timeline')
}

/** Commits the suggestion in review comment commentID to the PR branch. */
export function CommitSuggestion(commentID: number, commitMessage: string): Promise<model.SuggestionCommitResult> {
  return call('POST', `/pr/comments/${commentID}/suggestion`, { commit_message: commitMessage })
}

/** Merges the loaded PR with method "merge", "squash" or "rebase". */
export function MergePR(method: string): Promise<void> {
  return call('POST', '/pr/merge', { method })
}

/** Closes the loaded PR without merging. */
export function ClosePR(): Promise<void> {
  return call('POST', '/pr/close')
}

/** The files the loaded PR changes. */
export function GetPRFiles(): Promise<model.PRFileDTO[]> {
  return call('GET', '/pr/files')
}

/** The loaded PR's viewed marks. */
export function GetViewedFiles(): Promise<model.ViewedFilesDTO> {
  return call('GET', '/pr/files/viewed')
}

/** Marks a file viewed or not; true when its submodule's rows in GetPRFiles changed. */
export function SetFileViewed(submodule: string, path: string, pointer: boolean, viewed: boolean): Promise<boolean> {
  return call('POST', '/pr/files/viewed', { submodule, path, pointer, viewed })
}

/** A file's text at the loaded PR's head, or at the commit its submodule is bumped to. */
export function GetFileAtHead(submodule: string, path: string): Promise<string> {
  return call('GET', `/pr/files/head?${query({ submodule, path })}`)
}

/** A file's parsed diff. */
export function GetFileDiff(submodule: string, path: string, pointer: boolean): Promise<model.ParsedDiffDTO> {
  return call('GET', `/pr/files/diff?${query({ submodule, path, pointer })}`)
}

/** The loaded PR's review threads, resolved ones only with includeResolved. */
export function GetCommentThreads(includeResolved: boolean): Promise<model.CommentThreadDTO[]> {
  return call('GET', `/pr/threads?${query({ include_resolved: includeResolved })}`)
}

/** Fetches the loaded PR's threads and reviews again and returns every thread. */
export function ReloadReviewActivity(): Promise<model.CommentThreadDTO[]> {
  return call('POST', '/pr/threads/reload')
}

/** Replies to the thread whose root comment is threadRootID. */
export function ReplyToComment(threadRootID: number, body: string): Promise<model.ReviewCommentDTO> {
  return call('POST', `/pr/threads/${threadRootID}/replies`, { body })
}

/** Replaces the PR description or a comment body with next while GitHub still holds expected. */
export function UpdateBodyIfUnchanged(kind: string, id: number, expected: string, next: string): Promise<string> {
  return call('PUT', `/pr/bodies/${seg(kind)}/${id}`, { expected, next })
}

/** Deletes an issue or review comment. */
export function DeleteComment(kind: string, id: number): Promise<void> {
  return call('DELETE', `/pr/bodies/${seg(kind)}/${id}`)
}

/** Marks a thread resolved. */
export function ResolveThread(threadRootID: number): Promise<void> {
  return call('POST', `/pr/threads/${threadRootID}/resolve`)
}

/** Marks a thread unresolved. */
export function UnresolveThread(threadRootID: number): Promise<void> {
  return call('POST', `/pr/threads/${threadRootID}/unresolve`)
}

/** Restores the user's pending review on the loaded PR from GitHub. */
export function SyncPendingReview(): Promise<model.PendingReviewDTO> {
  return call('POST', '/pr/review/sync')
}

/** Adds a comment to the pending review. */
export function AddDraftComment(comment: model.DraftCommentDTO): Promise<model.PendingReviewDTO> {
  return call('POST', '/pr/review/drafts', comment)
}

/** Replaces the body of the draft at index while it still reads expected. */
export function UpdateDraftComment(index: number, expected: string, body: string): Promise<model.PendingReviewDTO> {
  return call('PUT', `/pr/review/drafts/${index}`, { expected, body })
}

/** Removes the draft at index while it still reads expected. */
export function DeleteDraftComment(index: number, expected: string): Promise<model.PendingReviewDTO> {
  return call('DELETE', `/pr/review/drafts/${index}`, { expected })
}

/** Posts an inline comment at once, outside the pending review. */
export function PostImmediateComment(comment: model.DraftCommentDTO): Promise<model.ReviewCommentDTO> {
  return call('POST', '/pr/comments', comment)
}

/** Submits the pending review. */
export function SubmitReview(req: model.ReviewSubmitRequest): Promise<model.ReviewSubmitResult> {
  return call('POST', '/pr/review/submit', req)
}

/** Drops the pending review, here and on GitHub. */
export function DiscardPendingReview(): Promise<void> {
  return call('DELETE', '/pr/review')
}

/** Where each submodule's pending drafts can go; retry looks up a failed submodule PR again now. */
export function SubmoduleDrafts(retry: boolean): Promise<model.SubmoduleDraftsDTO[]> {
  return call('GET', `/pr/review/submodules?${query({ retry })}`)
}
