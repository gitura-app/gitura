import { call, seg } from '@/lib/platform/http'
import type * as model from '@/types/model'

/** The guided review an agent or a launch asked to show, once; '' when none. */
export function TakeGuideOpen(): Promise<string> {
  return call('POST', '/guides/take-open')
}

/** Every guided review, most recently changed first. */
export function ListGuides(): Promise<model.GuideReviewSummary[]> {
  return call('GET', '/guides')
}

/** A guided review with its stops, verdicts and conversation. */
export function GetGuide(id: string): Promise<model.GuideReview> {
  return call('GET', `/guides/${seg(id)}`)
}

/** Removes a guided review. */
export function DeleteGuide(id: string): Promise<void> {
  return call('DELETE', `/guides/${seg(id)}`)
}

/** Records the reviewer's verdict and comment on a stop, with headSHA, the PR head they saw ('' when unknown). */
export function SetGuideVerdict(id: string, stopID: string, verdict: string, comment: string, headSHA: string): Promise<void> {
  return call('POST', `/guides/${seg(id)}/verdict`, { stop_id: stopID, verdict, comment, head_sha: headSHA })
}

/** Records the reviewer's comment on a stop, keeping the verdict the backend holds. */
export function SetGuideComment(id: string, stopID: string, comment: string): Promise<void> {
  return call('POST', `/guides/${seg(id)}/comment`, { stop_id: stopID, comment })
}

/** Sends the reviewer's message to the agent, about stopID or, when '', the whole review. */
export function PostGuideMessage(id: string, stopID: string, body: string): Promise<model.GuideMessage> {
  return call('POST', `/guides/${seg(id)}/messages`, { stop_id: stopID, body })
}

/** Tells the agent about diff comments the reviewer left at a stop. */
export function ReportGuideInlineComments(id: string, stopID: string, comments: model.GuideInlineComment[]): Promise<void> {
  return call('POST', `/guides/${seg(id)}/inline-comments`, { stop_id: stopID, comments })
}

/** Marks a guided review finished, which hands the reviewer's verdicts to the agent. */
export function FinishGuide(id: string): Promise<model.GuideReview> {
  return call('POST', `/guides/${seg(id)}/finish`)
}

/** Starts a guided review from the content of a tour.json file and returns its ID. */
export function ImportGuide(content: string): Promise<string> {
  return call('POST', '/guides', { content })
}

/** A guided review as a tour.json file to download; withResults keeps the verdicts, comments and conversation. */
export function ExportGuide(id: string, withResults: boolean): Promise<model.GuideTourFile> {
  return call('GET', `/guides/${seg(id)}/export?with_results=${withResults}`)
}

/** Posts one PR's verdict from a guided review to GitHub as a review and returns its URL. */
export function PublishGuideReview(id: string, choice: model.GuidePublishChoice): Promise<string> {
  return call('POST', `/guides/${seg(id)}/publish`, choice)
}

/** The review action GitHub would receive for verdict on pr. */
export function GuideEffectiveVerdict(pr: string, verdict: string): Promise<string> {
  return call('GET', `/guides/effective-verdict?${new URLSearchParams({ pr, verdict })}`)
}
