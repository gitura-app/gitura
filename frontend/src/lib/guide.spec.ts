import { describe, expect, it } from 'vitest'
import type * as model from '@/bindings/gitura/internal/model'
import { groupStops, isPublished, parsePRRef, postedThisSession, publishChoices, withPosted } from './guide'

const stop = (s: Partial<model.GuideStop>): model.GuideStop => ({ id: s.title ?? 'x', title: 'x', ...s }) as model.GuideStop

describe('publishChoices', () => {
  it('takes the strongest verdict per PR and joins the comments', () => {
    const choices = publishChoices([
      stop({ title: 'API', pr: 'a/b#1', verdict: 'approve', comment: 'ok' }),
      stop({ title: 'DB', pr: 'a/b#1', verdict: 'request_changes', comment: 'missing index' }),
      stop({ title: 'Web', pr: 'a/c#2', verdict: 'comment', comment: 'nit' }),
      stop({ title: 'Skipped', pr: 'a/d#3', verdict: 'skip' }),
      stop({ title: 'Open', pr: 'a/e#4' }),
      stop({ title: 'Local', local: { base: 'HEAD' } as model.GuideLocalTarget, verdict: 'approve' }),
    ])
    expect(choices).toEqual([
      { pr: 'a/b#1', verdict: 'REQUEST_CHANGES', body: '**API**\n\nok\n\n**DB**\n\nmissing index' },
      { pr: 'a/c#2', verdict: 'COMMENT', body: 'nit' },
    ])
  })
})

describe('groupStops', () => {
  it('keeps stop order and gathers each group where it first appears', () => {
    const groups = groupStops([stop({ title: 'a', group: 'A' }), stop({ title: 'b', group: 'B' }), stop({ title: 'c', group: 'A' })])
    expect(groups.map((g) => [g.group, g.stops.map((s) => s.index)])).toEqual([['A', [0, 2]], ['B', [1]]])
  })
})

describe('parsePRRef', () => {
  it('splits a canonical reference', () => {
    expect(parsePRRef('acme/api#12')).toEqual({ owner: 'acme', repo: 'api', number: 12 })
    expect(parsePRRef('acme#12')).toBeNull()
  })
})

describe('isPublished', () => {
  it('matches a posted review URL regardless of the ref\'s casing, and not a longer PR number', () => {
    const urls = ['https://github.com/Acme/API/pull/1#pullrequestreview-9']
    expect(isPublished('acme/api#1', urls)).toBe(true)
    expect(isPublished('acme/api#12', urls)).toBe(false)
  })
})

describe('postedThisSession', () => {
  it('keeps a guide\'s posted URLs across reopenings and merges them into a reloaded review', () => {
    postedThisSession('g1').add('https://github.com/a/b/pull/1#r')
    const review = withPosted({ published: ['https://github.com/a/b/pull/2#r'] } as model.GuideReview, postedThisSession('g1'))
    expect(review.published).toEqual(['https://github.com/a/b/pull/2#r', 'https://github.com/a/b/pull/1#r'])
    expect(postedThisSession('g2').size).toBe(0)
  })
})

describe('publishChoices casing', () => {
  it('treats owner/repo spelled in different casing as one PR, with the strongest verdict', () => {
    const choices = publishChoices([
      stop({ title: 'a', pr: 'Acme/API#1', verdict: 'approve' }),
      stop({ title: 'b', pr: 'acme/api#1', verdict: 'request_changes', comment: 'missing index' }),
    ])
    expect(choices).toHaveLength(1)
    expect(choices[0]).toMatchObject({ pr: 'Acme/API#1', verdict: 'REQUEST_CHANGES' })
  })
})
