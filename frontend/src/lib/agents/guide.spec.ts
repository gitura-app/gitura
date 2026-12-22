import { describe, expect, it } from 'vite-plus/test'
import type * as model from '@/types/model'
import { currentChoice, draftIdentity, draftsFor, forgetGuide, groupStops, isPublished, moveDraft, parsePRRef, postedThisSession, publishChoices, readOrder, saveChain, sentByStop, withPosted, writtenOn } from './guide'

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

describe('saveChain', () => {
  it('runs saves in order past a failure, and calls a read current only once every save queued before it landed', async () => {
    const chain = saveChain()
    const order: string[] = []
    let finish!: () => void
    const first = chain.add(() => new Promise<void>((resolve) => (finish = () => (order.push('first'), resolve()))))
    const failing = chain.add(() => Promise.reject(new Error('no')))
    const third = chain.add(async () => void order.push('third'))

    const during = chain.mark()
    expect(chain.current(during)).toBe(false)
    await new Promise((resolve) => setTimeout(resolve))
    finish()
    await first
    await expect(failing).rejects.toThrow('no')
    await third
    expect(order).toEqual(['first', 'third'])
    expect(chain.current(during), 'a read begun while a save ran may predate its write').toBe(false)
    expect(chain.current(chain.mark())).toBe(true)

    const read = chain.mark()
    void chain.add(async () => {})
    expect(chain.current(read)).toBe(false)
    await chain.settled()
    expect(chain.current(read)).toBe(false)
  })

  it('settles only once saves queued while it waits have too', async () => {
    const chain = saveChain()
    const finish: (() => void)[] = []
    const blocked = () => new Promise<void>((resolve) => finish.push(resolve))
    void chain.add(blocked)
    let settled = false
    void chain.settled().then(() => (settled = true))
    void chain.add(blocked)
    const tick = () => new Promise((resolve) => setTimeout(resolve))
    await tick()
    finish[0]()
    await tick()
    expect(settled).toBe(false)
    finish[1]()
    await tick()
    expect(settled).toBe(true)
  })
})

describe('readOrder', () => {
  it('drops a read that resolves after a newer one, by event cursor and then by request order', () => {
    const order = readOrder()
    const older = order.start()
    const newer = order.start()
    expect(order.accept(newer, 5)).toBe(true)
    expect(order.accept(older, 4)).toBe(false)
    expect(order.accept(older, 5)).toBe(false)
    const later = order.start()
    expect(order.accept(later, 5)).toBe(true)
    expect(order.accept(order.start(), 6)).toBe(true)
  })
})

describe('draftsFor', () => {
  it('keeps a guide\'s drafts across reopenings until the guide is deleted', () => {
    draftsFor('d1').messages.set('api', 'Why the retry?')
    draftsFor('d1').summary.set('acme/api#1', { body: 'edited', generated: 'gen', post: true })
    expect(draftsFor('d1').messages.get('api')).toBe('Why the retry?')
    expect(draftsFor('d2').messages.size).toBe(0)

    forgetGuide('d1')
    expect(draftsFor('d1').messages.size).toBe(0)
    expect(draftsFor('d1').summary.size).toBe(0)
  })
})

describe('currentChoice', () => {
  const review = (s: Partial<model.GuideReview> = {}) =>
    ({ stops: [stop({ title: 'a', pr: 'acme/api#1', verdict: 'approve', comment: 'fine' })], published: [], ...s }) as model.GuideReview

  it('is the ticked review as the summary would post it now', () => {
    const kept = new Map([['acme/api#1', { body: 'fine', generated: 'fine', post: true }]])
    expect(currentChoice(review(), kept, 'Acme/API#1')).toEqual({ pr: 'acme/api#1', verdict: 'APPROVE', body: 'fine' })

    kept.set('acme/api#1', { body: 'my words', generated: 'fine', post: true })
    expect(currentChoice(review(), kept, 'acme/api#1')?.body).toBe('my words')
  })

  it('follows the stops for a body that wasn\'t edited, and is gone once unticked or posted', () => {
    const kept = new Map([['acme/api#1', { body: 'old', generated: 'old', post: true }]])
    expect(currentChoice(review(), kept, 'acme/api#1')?.body).toBe('fine')

    expect(currentChoice(review({ published: ['https://github.com/acme/api/pull/1#r'] }), kept, 'acme/api#1')).toBeUndefined()
    kept.set('acme/api#1', { body: 'old', generated: 'old', post: false })
    expect(currentChoice(review(), kept, 'acme/api#1')).toBeUndefined()
  })
})

describe('sentByStop', () => {
  it('reports each sent draft at the stop it was written at, else at the stop the send started from', () => {
    const draft = (line: number, body: string) => ({ path: 'a.go', side: 'RIGHT', line, body }) as model.DraftCommentDTO
    const written = new Map([[JSON.stringify(['', 'a.go', 'RIGHT', 0, 1, 'one']), 'first']])
    const got = sentByStop([draft(1, 'one'), draft(2, 'two')], written, 'second')
    expect([...got]).toEqual([['first', [draft(1, 'one')]], ['second', [draft(2, 'two')]]])
    expect(written.size).toBe(0)
  })
})

describe('moveDraft', () => {
  it('keeps an edited draft at the stop it was written at', () => {
    const draft = (body: string) => ({ path: 'a.go', side: 'RIGHT', line: 1, body }) as model.DraftCommentDTO
    const written = new Map([[draftIdentity(draft('one')), 'first']])
    moveDraft(written, draft('one'), draft('uno'))
    expect([...sentByStop([draft('uno')], written, 'second').keys()]).toEqual(['first'])
    moveDraft(written, draft('missing'), draft('other'))
    expect(written.size).toBe(0)
  })
})

describe('writtenOn', () => {
  it('tells the same comment on the same line of two PRs apart', () => {
    const kept = draftsFor('two-prs')
    const same = { path: 'a.go', side: 'RIGHT', line: 1, body: 'nit' } as model.DraftCommentDTO
    writtenOn(kept, 'pr:a/b#1').set(draftIdentity(same), 'first')
    writtenOn(kept, 'pr:a/b#2').set(draftIdentity(same), 'second')
    expect([...sentByStop([same], writtenOn(kept, 'pr:a/b#1'), '').keys()]).toEqual(['first'])
    expect([...sentByStop([same], writtenOn(kept, 'pr:a/b#2'), '').keys()]).toEqual(['second'])
    forgetGuide('two-prs')
  })

  it('shares one record between spellings of a PR, not between paths', () => {
    const kept = draftsFor('casing')
    expect(writtenOn(kept, 'pr:Acme/API#1')).toBe(writtenOn(kept, 'pr:acme/api#1'))
    expect(writtenOn(kept, 'local:/Repo:HEAD')).not.toBe(writtenOn(kept, 'local:/repo:HEAD'))
    forgetGuide('casing')
  })
})
