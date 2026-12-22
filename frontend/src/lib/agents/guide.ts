import { reactive } from 'vue'
import type * as model from '@/types/model'

export type StopVerdict = '' | 'approve' | 'comment' | 'request_changes' | 'skip'
export type ReviewVerdict = 'APPROVE' | 'COMMENT' | 'REQUEST_CHANGES'

export const VERDICT_LABELS: Record<Exclude<StopVerdict, ''>, string> = {
  approve: 'Approve',
  comment: 'Comment',
  request_changes: 'Request changes',
  skip: 'Skip',
}

/** Splits a canonical `owner/repo#N` reference. */
export function parsePRRef(ref: string): { owner: string; repo: string; number: number } | null {
  const m = /^([^/\s]+)\/([^/#\s]+)#(\d+)$/.exec(ref)
  return m ? { owner: m[1], repo: m[2], number: Number(m[3]) } : null
}

/** Stops with the same key are reviewed in the same PR or checkout. */
export function targetKey(stop: model.GuideStop, localPath = ''): string {
  return stop.pr ? `pr:${stop.pr}` : `local:${localPath}:${stop.local?.base ?? ''}`
}

/** Stops in order, gathered under their group; a group shows where its first stop is. */
export function groupStops(stops: model.GuideStop[]): { group: string; stops: { stop: model.GuideStop; index: number }[] }[] {
  const groups: { group: string; stops: { stop: model.GuideStop; index: number }[] }[] = []
  stops.forEach((stop, index) => {
    const group = stop.group ?? ''
    let g = groups.find((x) => x.group === group)
    if (!g) groups.push((g = { group, stops: [] }))
    g.stops.push({ stop, index })
  })
  return groups
}

/** Whether one of the posted review URLs is on the `owner/repo#N` PR. */
export function isPublished(pr: string, urls: string[]): boolean {
  const p = parsePRRef(pr)
  // GitHub's URLs use the repo's real casing, which the tour's ref may not.
  const prURL = p && `https://github.com/${p.owner}/${p.repo}/pull/${p.number}`.toLowerCase()
  return !!prURL && urls.some((raw) => {
    const u = raw.toLowerCase()
    return u === prURL || u.startsWith(prURL + '#') || u.startsWith(prURL + '/')
  })
}

const RANK: Record<string, number> = { approve: 1, comment: 2, request_changes: 3 }
const REVIEW: Record<string, ReviewVerdict> = { approve: 'APPROVE', comment: 'COMMENT', request_changes: 'REQUEST_CHANGES' }

/**
 * The GitHub review each PR would get from its stops' verdicts: the strongest of them, with the stops' comments as
 * the body. Skipped and undecided stops don't count; a PR with none decided gets no review.
 */
export function publishChoices(stops: model.GuideStop[]): model.GuidePublishChoice[] {
  // Keyed case-insensitively: GitHub treats owner/repo that way, so stops spelling it differently are one PR.
  const byPR = new Map<string, { pr: string; decided: model.GuideStop[] }>()
  for (const s of stops) {
    if (s.pr && s.verdict && RANK[s.verdict]) {
      const key = s.pr.toLowerCase()
      const group = byPR.get(key) ?? { pr: s.pr, decided: [] }
      group.decided.push(s)
      byPR.set(key, group)
    }
  }
  return [...byPR.values()].map(({ pr, decided }) => {
    const strongest = decided.reduce((a, b) => (RANK[b.verdict ?? ''] > RANK[a.verdict ?? ''] ? b : a))
    const commented = decided.flatMap((s) => {
      const comment = s.comment?.trim()
      return comment ? [{ title: s.title, comment }] : []
    })
    const body = commented.length === 1 && decided.length === 1
      ? commented[0].comment
      : commented.map((s) => `**${s.title}**\n\n${s.comment}`).join('\n\n')
    return { pr, verdict: REVIEW[strongest.verdict ?? ''], body }
  })
}

const posted = new Map<string, Set<string>>()

/**
 * Review URLs GitHub accepted for a guide while the app runs. The store records them too, but a failed record write
 * must still never lead the summary to offer a repost, even after the guide is closed and reopened.
 */
export function postedThisSession(guideId: string): Set<string> {
  let s = posted.get(guideId)
  if (!s) posted.set(guideId, (s = new Set()))
  return s
}

/**
 * What a guide's reviewer wrote but hasn't sent: messages to the agent by stop, the summary's choices by PR, and the
 * stop each diff draft was written at, by its change's targetKey and then draftIdentity.
 */
export interface GuideDrafts {
  messages: Map<string, string>
  summary: Map<string, SummaryChoice>
  inline: Map<string, Map<string, string>>
}

const drafts = new Map<string, GuideDrafts>()

/** A guide's unsent drafts, kept while the app runs so leaving the guide and coming back keeps them. */
export function draftsFor(guideId: string): GuideDrafts {
  let d = drafts.get(guideId)
  if (!d) drafts.set(guideId, (d = { messages: new Map(), summary: new Map(), inline: new Map() }))
  return d
}

/** The stop each draft on change was written at; kept per change, as two PRs can have the same comment on the same line. */
export function writtenOn(kept: GuideDrafts, change: string): Map<string, string> {
  // GitHub ignores the case of owner/repo, so stops spelling it differently share one pending review.
  const key = change.startsWith('pr:') ? change.toLowerCase() : change
  let w = kept.inline.get(key)
  if (!w) kept.inline.set(key, (w = new Map()))
  return w
}

/** Tells a diff draft apart from the others in its pending review, as the pending review returns it. */
export const draftIdentity = (d: model.DraftCommentDTO): string =>
  JSON.stringify([d.submodule || '', d.path, d.side, d.start_line || 0, d.line, d.body, ...(d.thread_id ? [d.thread_id] : [])])

/** Keeps an edited draft at the stop it was written at: its identity includes the body. */
export function moveDraft(written: Map<string, string>, from: model.DraftCommentDTO, to: model.DraftCommentDTO): void {
  const key = draftIdentity(from)
  const id = written.get(key)
  if (id === undefined) return
  written.delete(key)
  written.set(draftIdentity(to), id)
}

/**
 * Sent drafts by the stop to report them at: the stop each was written at, else fallback. Forgets the drafts in
 * written, as they are sent.
 */
export function sentByStop(drafts: model.DraftCommentDTO[], written: Map<string, string>, fallback: string): Map<string, model.DraftCommentDTO[]> {
  const byStop = new Map<string, model.DraftCommentDTO[]>()
  for (const d of drafts) {
    const key = draftIdentity(d)
    const id = written.get(key) || fallback
    written.delete(key)
    if (id) byStop.set(id, [...(byStop.get(id) ?? []), d])
  }
  return byStop
}

/** Drops what is kept for a deleted guide. */
export function forgetGuide(guideId: string): void {
  drafts.delete(guideId)
  posted.delete(guideId)
}

/**
 * The review the summary would post on pr now: its strongest verdict, the action GitHub would receive for it when
 * known, and the body as kept, edited or regenerated from the stops. Undefined once it isn't ticked, has nothing to post, or was posted.
 */
export function currentChoice(review: model.GuideReview, kept: Map<string, SummaryChoice>, pr: string): model.GuidePublishChoice | undefined {
  const c = publishChoices(review.stops).find((x) => x.pr.toLowerCase() === pr.toLowerCase())
  const k = kept.get(pr.toLowerCase())
  if (!c || !k?.post || isPublished(c.pr, review.published)) return undefined
  return { pr: c.pr, verdict: c.verdict, effective: effectiveVerdict(c.pr, c.verdict), body: k.body !== k.generated ? k.body : c.body }
}

const effective = reactive(new Map<string, string>())
const effectiveKey = (pr: string, verdict: string) => `${pr.toLowerCase()} ${verdict}`

/**
 * The action GitHub would receive for verdict on pr, once learned: COMMENT on the viewer's own PR, which GitHub
 * doesn't let its author approve or request changes on. Undefined until learned.
 */
export function effectiveVerdict(pr: string, verdict: string): string | undefined {
  return verdict === 'COMMENT' ? verdict : effective.get(effectiveKey(pr, verdict))
}

/** Records the action GitHub would receive for verdict on pr. */
export function learnEffectiveVerdict(pr: string, verdict: string, action: string): void {
  effective.set(effectiveKey(pr, verdict), action)
}

/** The review with `urls` added to its posted reviews. */
export function withPosted(review: model.GuideReview, urls: Set<string>): model.GuideReview {
  review.published = [...new Set([...(review.published ?? []), ...urls])]
  return review
}

/**
 * Runs saves one after another, in order, and tells whether a read is current: one started before a save that
 * hasn't landed, or that landed since, may hold what the save replaced.
 */
export function saveChain() {
  let tail = Promise.resolve()
  let queued = 0
  let landed = 0
  return {
    /** Queues call, after every save queued before it, failed or not; the result settles as call does. */
    add(call: () => Promise<void>): Promise<void> {
      queued++
      const run = tail.then(call).finally(() => void landed++)
      tail = run.catch(() => {})
      return run
    },
    /** Settles once every save has, including ones queued while it waits. */
    async settled(): Promise<void> {
      let seen
      do {
        seen = queued
        await tail
      } while (seen !== queued)
    },
    /** A mark to take before a read. */
    mark: () => ({ queued, landed }),
    /**
     * Whether a read started at mark can be applied: no save was running then, as one that lands after the
     * read began may not be in it, and none was queued since or is running now.
     */
    current: (mark: { queued: number; landed: number }): boolean => mark.landed === mark.queued && mark.queued === queued && landed === queued,
  }
}


let revisions = 0
/** A new edit revision, unique across stop panels, so a save's late failure can tell whether the box changed since. */
export const nextRevision = (): number => ++revisions

/** Comment text whose save failed, with the edit revision that save carried. */
export interface UnsavedComment {
  text: string
  revision: number
}

/**
 * Orders review reads, which can resolve out of order: one is applied only if it is at least as new as the last
 * applied, by its event cursor and, on a tie, by when it was requested.
 */
export function readOrder() {
  let requested = 0
  let seq = -1
  let request = 0
  return {
    /** A ticket to take when a read starts. */
    start: (): number => ++requested,
    /** Whether the read with ticket, at event cursor lastSeq, is newer than what was applied; records it if so. */
    accept(ticket: number, lastSeq: number): boolean {
      if (lastSeq < seq || (lastSeq === seq && ticket < request)) return false
      seq = lastSeq
      request = ticket
      return true
    },
  }
}

/** What the reviewer chose for a PR's post, kept by the guide so leaving the summary doesn't reset it. */
export interface SummaryChoice {
  body: string
  /** The body last generated from the stop comments; a body that differs was edited. */
  generated: string
  post: boolean
}
