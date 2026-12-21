import { describe, expect, it } from 'vite-plus/test'
import type { GrillQuestion, GrillSession } from '@/types/model'
import { answerLabel, busy, closed, level, listening, mainAction, pickAnswer, picked, preview, replying, rounds, shownAnswer, sortQuestions, unsettled } from './grill'

const question = (q: Partial<GrillQuestion>): GrillQuestion => ({
  id: 'q1', round: 1, title: 'T', level: 'check', level_reason: '', rec: { option: 'A', why: 'w' }, status: 'open', answer: null,
  updated: false, explore: [], exploring: false, messages: [], ...q,
})

const session = (g: Partial<GrillSession>): GrillSession => ({
  id: 'g', topic: '', intent: '', doc: '', project: '', status: 'open', note: '', settled: false, use_subagent: true, axes: [], terms: [], questions: [],
  visual: { kind: '', version: 0, note: '', html: '', out_of_date: false, drawing: false, messages: [] }, staged: [], listen_until: '',
  working: false, working_since: '', pending: [], handled_seq: 0, last_seq: 0, created_at: '', updated_at: '', ...g,
})

describe('sortQuestions', () => {
  it('orders by round, then level, then id', () => {
    const qs = [
      question({ id: 'q10', round: 2, level: 'skim' }),
      question({ id: 'q2', round: 2, level: 'careful' }),
      question({ id: 'q9', round: 2, level: 'skim' }),
      question({ id: 'q1', round: 1, level: 'skim' }),
    ]
    expect(sortQuestions(qs).map((q) => q.id)).toEqual(['q1', 'q2', 'q9', 'q10'])
    expect(rounds(qs)).toEqual([2, 1])
  })

  it('reads an unknown level, even a prototype key, as check', () => {
    expect(level(question({ level: 'constructor' }))).toBe('check')
  })
})

describe('pickAnswer', () => {
  it('accepts the recommendation and picks other options on a single choice', () => {
    const q = question({})
    expect(pickAnswer(q, [], 'A')).toEqual({ kind: 'accept' })
    expect(pickAnswer(q, [], 'B')).toEqual({ kind: 'option', option: 'B' })
  })

  it('toggles options on a multi question, and an exact recommended set is an accept', () => {
    const q = question({ multi: true, rec: { options: ['A', 'C'], why: 'w' } })
    const staged = [{ type: 'answer', question_id: 'q1', answer: { kind: 'option', options: ['A'] } }]
    expect(pickAnswer(q, staged, 'C')).toEqual({ kind: 'accept' })
    expect(pickAnswer(q, staged, 'B')).toEqual({ kind: 'option', options: ['A', 'B'] })
    expect(pickAnswer(q, staged, 'A')).toBeNull()
  })
})

describe('shownAnswer', () => {
  it('prefers a staged answer or deferral over the recorded answer', () => {
    const q = question({ status: 'answered', answer: { kind: 'option', option: 'B' } })
    expect(picked(q, [])).toEqual(['B'])
    expect(picked(q, [{ type: 'answer', question_id: 'q1', answer: { kind: 'accept' } }])).toEqual(['A'])
    expect(shownAnswer(q, [{ type: 'defer', question_id: 'q1' }])).toBeNull()
  })

  it('counts questions without an answer, recorded or staged, as unsettled', () => {
    const qs = [question({ id: 'q1', status: 'answered', answer: { kind: 'accept' } }), question({ id: 'q2' }), question({ id: 'q3', status: 'deferred' })]
    expect(unsettled(qs, [])).toBe(2)
    expect(unsettled(qs, [{ type: 'answer', question_id: 'q2', answer: { kind: 'accept' } }])).toBe(1)
    expect(unsettled(qs, [{ type: 'defer', question_id: 'q1' }])).toBe(3)
  })
})

describe('labels', () => {
  it('labels answers and previews the latest message', () => {
    expect(answerLabel(question({ answer: { kind: 'accept' } }))).toBe('A (recommended)')
    expect(answerLabel(question({ answer: { kind: 'text', text: 'Mix' } }))).toBe('“Mix”')
    expect(preview(question({ body: 'Context.' }))).toBe('Context.')
    expect(preview(question({ messages: [{ seq: 1, author: 'agent', body: 'Use **B** and `x`', created_at: '' }] }))).toBe('Agent: Use B and x')
  })
})

describe('mainAction', () => {
  it('follows the grill state', () => {
    const s = { finished: false, working: false, docAsked: false, settled: true, staged: 0, unsettled: 0 }
    expect(mainAction({ ...s, finished: true })).toEqual({ main: 'openDoc', menu: null })
    expect(mainAction({ ...s, working: true, staged: 2 })).toEqual({ main: 'working', menu: null })
    expect(mainAction({ ...s, working: true, docAsked: true })).toEqual({ main: 'working', menu: null })
    expect(mainAction({ ...s, docAsked: true, staged: 1 })).toEqual({ main: 'docAsked', menu: null })
    expect(mainAction({ ...s, staged: 2, unsettled: 1 })).toEqual({ main: 'send', menu: 'sendAndFinish' })
    expect(mainAction({ ...s, unsettled: 1 })).toEqual({ main: 'sendDisabled', menu: 'finishNow' })
    expect(mainAction({ ...s, staged: 1 })).toEqual({ main: 'sendAndFinish', menu: 'sendOnly' })
    expect(mainAction(s)).toEqual({ main: 'finish', menu: 'askMore' })
    expect(mainAction({ ...s, settled: false })).toEqual({ main: 'askMore', menu: 'finishNow' })
    expect(mainAction({ ...s, settled: false, staged: 1 })).toEqual({ main: 'send', menu: 'sendAndFinish' })
    expect(mainAction({ ...s, settled: false, unsettled: 1 })).toEqual({ main: 'sendDisabled', menu: 'finishNow' })
  })
})

describe('agent state', () => {
  it('closes the grill once a finish waits, not only once it is finished', () => {
    expect(closed(session({}))).toBe(false)
    expect(closed(session({ pending: [{ type: 'finish' }] }))).toBe(true)
    expect(closed(session({ status: 'finished' }))).toBe(true)
  })

  it('reads listening from listen_until and replying from pending notes', () => {
    const g = session({ listen_until: '2026-01-01T00:00:10.000Z', pending: [{ type: 'note', question_id: 'q2', text: 'why' }] })
    expect(listening(g, Date.parse('2026-01-01T00:00:05Z'))).toBe(true)
    expect(listening(g, Date.parse('2026-01-01T00:00:15Z'))).toBe(false)
    expect(replying(g, 'q2')).toBe(true)
    expect(replying(g, 'q1')).toBe(false)
  })

  it('is busy only when an agent listened as the oldest unhandled send arrived', () => {
    const g = session({ working: true, working_since: '2026-01-01T00:00:05.000Z', listen_until: '2026-01-01T00:00:10.000Z' })
    expect(busy(g)).toBe(true)
    expect(busy(session({ ...g, listen_until: '2026-01-01T00:00:01.000Z' }))).toBe(false)
    expect(busy(session({ ...g, working: false }))).toBe(false)
  })
})
