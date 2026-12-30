import { describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import type * as model from '@/types/model'
import GuideSummary from './GuideSummary.vue'

const lookup = vi.fn((pr: string, verdict: string) => Promise.resolve(pr === 'acme/mine#1' || pr === 'acme/flaky#1' ? 'COMMENT' : verdict))
vi.mock('@/api/guide', () => ({
  GuideEffectiveVerdict: (pr: string, verdict: string) => lookup(pr, verdict),
}))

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
    const link = w.get('a[href="https://github.com/acme/api/pull/1#pullrequestreview-9"]')
    expect(link.text()).toBe('acme/api#1')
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

  it('shows and posts the comment GitHub receives for an approval on your own PR', async () => {
    const w = mount(GuideSummary, { props: { review: review([{ pr: 'acme/mine#1', verdict: 'approve' }]), busy: false } })
    await flushPromises()
    expect(w.text()).toContain("Comment: GitHub doesn’t let you approve or request changes on your own PR")
    await w.find('button[role=checkbox]').trigger('click')
    expect(w.text()).toContain('needs a comment to comment')

    await w.find('textarea').setValue('mine')
    await w.findAll('button').find((b) => b.text().includes('Post 1 review'))?.trigger('click')
    expect(w.emitted('publish')).toEqual([[[{ pr: 'acme/mine#1', verdict: 'APPROVE', effective: 'COMMENT', body: 'mine' }]]])
  })

  it('shows a failed lookup of what GitHub would receive, and asks again on retry', async () => {
    lookup.mockRejectedValueOnce(new Error('offline'))
    const w = mount(GuideSummary, { props: { review: review([{ pr: 'acme/flaky#1', verdict: 'approve' }]), busy: false } })
    await flushPromises()
    expect(w.text()).toContain('offline')
    await w.findAll('button').find((b) => b.text() === 'Retry')?.trigger('click')
    await flushPromises()
    expect(w.text()).not.toContain('offline')
    expect(w.text()).toContain("Comment: GitHub doesn’t let you approve")
  })
})
