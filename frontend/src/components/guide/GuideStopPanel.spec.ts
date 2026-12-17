import { describe, expect, it } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import type * as model from '@/types/model'
import GuideStopPanel from './GuideStopPanel.vue'

const stop = (s: Partial<model.GuideStop> = {}) =>
  ({ id: 'api', title: 'API', pr: 'acme/api#1', focus: [{ path: 'a.go', side: 'RIGHT', start_line: 3, end_line: 9 }], ...s }) as model.GuideStop

// Emitted payloads without the trailing edit revision.
const args = (w: ReturnType<typeof mount>, e: string, i = 0) => (w.emitted(e)?.at(i) as unknown[] | undefined)?.slice(0, -1)

const verdictButton = (w: ReturnType<typeof mount>, label: string) => w.get(`[role=group] [aria-label="${label}"]`)
const box = (w: ReturnType<typeof mount>) => w.get('textarea')

describe('GuideStopPanel', () => {
  it('records a verdict with the box text as its note, and clears the verdict when clicked again', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: false } })
    await box(w).setValue('needs a test')
    await verdictButton(w, 'Request changes').trigger('click')
    expect(args(w, 'decide', 0)).toEqual(['api', 'request_changes', 'needs a test'])
    expect((box(w).element as HTMLTextAreaElement).value).toBe('')

    await w.setProps({ stop: stop({ verdict: 'request_changes', comment: 'needs a test' }) })
    await verdictButton(w, 'Request changes').trigger('click')
    expect(args(w, 'decide', 1)).toEqual(['api', '', 'needs a test'])
  })

  it('replaces the note when the chosen verdict is clicked with new text', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ verdict: 'approve', comment: 'old' }), messages: [], agent: false } })
    await box(w).setValue('new')
    await verdictButton(w, 'Approve').trigger('click')
    expect(args(w, 'decide')).toEqual(['api', 'approve', 'new'])
  })

  it('edits and clears the saved note', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ verdict: 'approve', comment: 'lgtm' }), messages: [], agent: false } })
    expect(w.text()).toContain('lgtm')
    await w.get('[aria-label="Edit note"]').trigger('click')
    expect((box(w).element as HTMLTextAreaElement).value).toBe('lgtm')
    expect(w.find('[aria-label="Edit note"]').exists()).toBe(false)

    await w.get('[aria-label="Clear note"]').trigger('click')
    expect(args(w, 'comment')).toEqual(['api', ''])
    expect(w.emitted('decide')).toBeUndefined()
  })

  it('shows note text whose save failed over the reloaded saved note', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    await w.setProps({ unsaved: { text: 'the text that failed', revision: 1 } })
    expect(w.text()).toContain('the text that failed')
    expect(w.text()).not.toContain('old')
    await verdictButton(w, 'Approve').trigger('click')
    expect(args(w, 'decide')).toEqual(['api', 'approve', 'the text that failed'])
  })

  it('offers the clear again when clearing the note failed', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'lgtm' }), messages: [], agent: false } })
    await w.setProps({ unsaved: { text: '', revision: 1 } })
    expect(w.text()).toContain('lgtm')
    await w.get('[aria-label="Clear note"]').trigger('click')
    expect(args(w, 'comment')).toEqual(['api', ''])
  })

  it('keeps a message typed while the previous one was sending', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true } })
    await box(w).setValue('first')
    await w.findAll('button').find((b) => b.text() === 'Ask')?.trigger('click')
    const message = w.emitted<[string, (sent: boolean) => void]>('message')?.[0]
    expect(message?.[0]).toBe('first')
    await box(w).setValue('second')
    message?.[1](true)
    await w.vm.$nextTick()
    expect((box(w).element as HTMLTextAreaElement).value).toBe('second')
  })

  it('shows the checkout repo while no folder is chosen', () => {
    const w = mount(GuideStopPanel, {
      props: { stop: stop({ pr: undefined, local: { repo: 'acme/web', base: 'merge-base' } }), messages: [], agent: false, localPath: '' },
    })
    expect(w.text()).toContain('acme/web')
  })

  it('shows the focus range and the conversation only when an agent follows', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: false } })
    expect(w.text()).toContain('a.go:3–9')
    expect(w.find('[aria-label="Message to the agent"]').exists()).toBe(false)
    await w.find('[title="Show a.go:3–9"]').trigger('click')
    expect(w.emitted('focus')?.[0]).toEqual([stop().focus?.[0]])

    await w.setProps({ agent: true, messages: [{ seq: 1, stop_id: 'api', author: 'agent', body: 'Look at the retry.', created_at: '' }] })
    expect(w.text()).toContain('Look at the retry.')
  })

  it('shows a shared tour\'s conversation as history without an agent, and no message box', async () => {
    const w = mount(GuideStopPanel, {
      props: { stop: stop(), agent: false, messages: [{ seq: 1, stop_id: 'api', author: 'user', body: 'Why the retry?', created_at: '', imported: true }] },
    })
    expect(w.text()).toContain('Why the retry?')
    expect(w.text()).toContain('from the shared tour')
    expect(w.find('[aria-label="Message to the agent"]').exists()).toBe(false)
  })

  it('holds postable verdicts until the diff on screen is known to be current, saying why', async () => {
    const why = "The PR's changes didn't load; refresh it to choose a verdict"
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: false, verdictsBlocked: why } })
    expect(verdictButton(w, 'Approve').attributes('disabled')).toBeDefined()
    expect(verdictButton(w, 'Approve').attributes('title')).toBe(why)
    expect(verdictButton(w, 'Skip').attributes('disabled')).toBeUndefined()
    await w.setProps({ verdictsBlocked: '' })
    await verdictButton(w, 'Approve').trigger('click')
    expect(args(w, 'decide')).toEqual(['api', 'approve', ''])
  })

  it('hands an unsent message to the guide and shows it again when the stop is reopened', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true } })
    await w.find('[aria-label="Message to the agent"]').setValue('Why the retry?')
    const kept = w.emitted('update:draft')?.at(-1)?.[0] as string
    expect(kept).toBe('Why the retry?')
    w.unmount()

    const back = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true, draft: kept } })
    expect((back.find('[aria-label="Message to the agent"]').element as HTMLTextAreaElement).value).toBe('Why the retry?')
  })

  it('empties a remounted box when the message it still shows was sent from the earlier panel', async () => {
    const value = (w: ReturnType<typeof mount>) => (w.find('[aria-label="Message to the agent"]').element as HTMLTextAreaElement).value
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true, draft: 'Why the retry?' } })
    await w.setProps({ draft: undefined })
    expect(value(w)).toBe('')

    const edited = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true, draft: 'Why the retry?' } })
    await edited.find('[aria-label="Message to the agent"]').setValue('And the timeout?')
    await edited.setProps({ draft: undefined })
    expect(value(edited)).toBe('And the timeout?')
  })
})
