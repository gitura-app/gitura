import type * as model from '@/types/model'

export type GrillLevel = 'careful' | 'yours' | 'check' | 'skim'

export const LEVELS: Record<GrillLevel, { label: string; help: string; rank: number }> = {
  careful: { label: 'Careful', help: 'High stakes and a close call. This is where your time goes.', rank: 0 },
  yours: { label: 'Your call', help: 'Taste or wording the agent can’t judge. It shows its lean, not ratings.', rank: 1 },
  check: { label: 'Check', help: 'High stakes but a clear answer. Confirm the recommendation.', rank: 2 },
  skim: { label: 'Skim', help: 'Low stakes. Accepting the recommendation is fine.', rank: 3 },
}

export function level(q: model.GrillQuestion): GrillLevel {
  return Object.hasOwn(LEVELS, q.level) ? (q.level as GrillLevel) : 'check'
}

/** Rounds in order, then the questions that need the most attention first. */
export function sortQuestions(questions: model.GrillQuestion[]): model.GrillQuestion[] {
  return [...questions].sort(
    (a, b) => a.round - b.round || LEVELS[level(a)].rank - LEVELS[level(b)].rank || a.id.localeCompare(b.id, undefined, { numeric: true }),
  )
}

/** The rounds asked so far, newest first. */
export function rounds(questions: model.GrillQuestion[]): number[] {
  return [...new Set(questions.map((q) => q.round))].sort((a, b) => b - a)
}

export const isOpen = (q: model.GrillQuestion) => q.status === 'open' || q.status === 'reopened'

export const stagedFor = (staged: model.GrillAction[], id: string) => staged.filter((a) => a.question_id === id)

const stagedChoice = (staged: model.GrillAction[], id: string) => stagedFor(staged, id).find((a) => a.type === 'answer' || a.type === 'defer')

/** The answer the question shows: a staged one, else the recorded one; none when deferral is staged. */
export function shownAnswer(q: model.GrillQuestion, staged: model.GrillAction[]): model.GrillAnswer | null {
  const choice = stagedChoice(staged, q.id)
  if (choice) return choice.type === 'answer' ? (choice.answer ?? null) : null
  return q.answer
}

export function deferShown(q: model.GrillQuestion, staged: model.GrillAction[]): boolean {
  const choice = stagedChoice(staged, q.id)
  return choice ? choice.type === 'defer' : q.status === 'deferred'
}

function recKeys(q: model.GrillQuestion): string[] {
  return q.multi ? (q.rec.options ?? []) : q.rec.option ? [q.rec.option] : []
}

export const isRec = (q: model.GrillQuestion, key: string) => recKeys(q).includes(key)

/** The option keys the question shows as picked. */
export function picked(q: model.GrillQuestion, staged: model.GrillAction[]): string[] {
  const a = shownAnswer(q, staged)
  if (!a) return []
  if (a.kind === 'accept') return recKeys(q)
  if (a.kind === 'option') return q.multi ? (a.options ?? []) : a.option ? [a.option] : []
  return []
}

/** The user's own words, when that is the answer the question shows. */
export function ownText(q: model.GrillQuestion, staged: model.GrillAction[]): string {
  const a = shownAnswer(q, staged)
  return a?.kind === 'text' ? (a.text ?? '') : ''
}

const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every((k) => b.includes(k))

/**
 * The answer clicking option key gives: on a multi question it toggles key in the picked set, and null means the set
 * is now empty. Picking exactly the recommendation is an accept.
 */
export function pickAnswer(q: model.GrillQuestion, staged: model.GrillAction[], key: string): model.GrillAnswer | null {
  if (!q.multi) return key === q.rec.option ? { kind: 'accept' } : { kind: 'option', option: key }
  const cur = picked(q, staged)
  const next = (cur.includes(key) ? cur.filter((k) => k !== key) : [...cur, key]).sort()
  if (!next.length) return null
  return sameSet(next, recKeys(q)) ? { kind: 'accept' } : { kind: 'option', options: next }
}

/** The answer as the question list shows it, e.g. `B` or `A (recommended)`. */
export function answerLabel(q: model.GrillQuestion): string {
  const a = q.answer
  if (!a) return ''
  if (a.kind === 'accept') return `${recKeys(q).join(', ') || 'Recommended'}${recKeys(q).length ? ' (recommended)' : ''}`
  if (a.kind === 'text') return `“${a.text ?? ''}”`
  return q.multi ? (a.options ?? []).join(', ') : (a.option ?? '')
}

// Emphasis and code marks, which a one-line preview shows as plain text.
const inlineMarks = /\*\*|__|`/g

/** The question row's second line: the latest message when there is a discussion, else the question's context. */
export function preview(q: model.GrillQuestion): string {
  const last = q.messages.at(-1)
  return (last ? `${last.author === 'agent' ? 'Agent' : 'You'}: ${last.body}` : (q.body ?? '')).replace(inlineMarks, '')
}

/** Questions with no answer, recorded or staged. */
export function unsettled(questions: model.GrillQuestion[], staged: model.GrillAction[]): number {
  return questions.filter((q) => !shownAnswer(q, staged)).length
}

/** Whether an agent is waiting for sends, or just was and is about to wait again. */
export const listening = (g: model.GrillSession, now: number) => !!g.listen_until && Date.parse(g.listen_until) > now

/**
 * Whether an agent is handling the user's sends: one was listening when the oldest unhandled send arrived. Sends made
 * while nobody listened just wait for an agent to resume.
 */
export const busy = (g: model.GrillSession) => g.working && !!g.listen_until && Date.parse(g.listen_until) >= Date.parse(g.working_since)

/** Whether the agent owes a reply on question id: the user sent a note on it the agent hasn't handled. */
export const replying = (g: model.GrillSession, id: string) => g.pending.some((a) => a.type === 'note' && a.question_id === id)

export const finishAsked = (g: model.GrillSession) => g.pending.some((a) => a.type === 'finish')

/** Whether the grill takes no more input: anything sent after a finish would go unread, since the agent ends the grill. */
export const closed = (g: model.GrillSession) => g.status === 'finished' || finishAsked(g)

export type GrillMain = 'openDoc' | 'working' | 'docAsked' | 'send' | 'sendDisabled' | 'sendAndFinish' | 'finish' | 'askMore'
export type GrillMenu = 'sendAndFinish' | 'finishNow' | 'sendOnly' | 'askMore' | null

/**
 * The header's split button: its main action follows the grill's state, and its menu holds the other one. Once every
 * question has an answer, the agent's `settled` picks the main action: writing the doc, or asking for another round.
 */
export function mainAction(s: {
  finished: boolean
  working: boolean
  docAsked: boolean
  settled: boolean
  staged: number
  unsettled: number
}): { main: GrillMain; menu: GrillMenu } {
  if (s.finished) return { main: 'openDoc', menu: null }
  if (s.working) return { main: 'working', menu: null }
  if (s.docAsked) return { main: 'docAsked', menu: null }
  if (s.unsettled) return s.staged ? { main: 'send', menu: 'sendAndFinish' } : { main: 'sendDisabled', menu: 'finishNow' }
  if (s.settled) return s.staged ? { main: 'sendAndFinish', menu: 'sendOnly' } : { main: 'finish', menu: 'askMore' }
  return s.staged ? { main: 'send', menu: 'sendAndFinish' } : { main: 'askMore', menu: 'finishNow' }
}
