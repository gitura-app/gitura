import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type * as model from '@/bindings/gitura/internal/model'
import GuideSummary from './GuideSummary.vue'

const review = (stops: Partial<model.GuideStop>[], published: string[] = []) =>
  ({
    id: 'r',
    title: 'R',
    intro_md: '',
    outro_md: '',
    status: 'open',
    agent: false,
    stops: stops.map((s, i) => ({ id: `s${i}`, title: `Stop ${i}`, pr: 'acme/api#1', ...s })),
    messages: [],
    published,
    last_seq: 0,
    created_at: '',
    updated_at: '',
  }) as model.GuideReview

const body = (w: ReturnType<typeof mount>) => (w.find('textarea').element as HTMLTextAreaElement).value

describe('GuideSummary', () => {
  it('follows the stop comments until the reviewer edits the body', async () => {
    const w = mount(GuideSummary, { props: { review: review([{ verdict: 'approve', comment: 'ok' }]), busy: false } })
    await w.find('button[role=checkbox]').trigger('click')
    expect(body(w)).toBe('ok')

    await w.setProps({ review: review([{ verdict: 'request_changes', comment: 'missing index' }]) })
    expect(body(w)).toBe('missing index')

    await w.find('textarea').setValue('my words')
    await w.setProps({ review: review([{ verdict: 'request_changes', comment: 'missing index!' }]) })
    expect(body(w)).toBe('my words')
  })

  it('leaves out a PR that already has a posted review', () => {
    const w = mount(GuideSummary, {
      props: { review: review([{ verdict: 'approve' }], ['https://github.com/acme/api/pull/1#pullrequestreview-9']), busy: false },
    })
    expect(w.text()).not.toContain('Post verdicts to GitHub')
    expect(w.text()).toContain('acme/api/pull/1')
  })

  it('keeps an edited body and the ticked PRs when the summary is opened again', async () => {
    const kept = new Map()
    const r = review([{ verdict: 'request_changes', comment: 'missing index' }])
    const w = mount(GuideSummary, { props: { review: r, busy: false, kept } })
    await w.find('button[role=checkbox]').trigger('click')
    await w.find('textarea').setValue('my words')
    w.unmount()

    const back = mount(GuideSummary, { props: { review: r, busy: false, kept } })
    expect(body(back)).toBe('my words')
  })
})

