import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type * as model from '@/bindings/gitura/internal/model'
import GuideStopPanel from './GuideStopPanel.vue'

const stop = (s: Partial<model.GuideStop> = {}) =>
  ({ id: 'api', title: 'API', pr: 'acme/api#1', focus: [{ path: 'a.go', side: 'RIGHT', start_line: 3, end_line: 9 }], ...s }) as model.GuideStop

// Emitted payloads without the trailing edit revision.
const args = (w: ReturnType<typeof mount>, e: string, i = 0) => (w.emitted(e)?.at(i) as unknown[] | undefined)?.slice(0, -1)
// The edit revision a comment save carried, as the page hands it back with a failure.
const revisionOf = (w: ReturnType<typeof mount>, i = 0) => (w.emitted('comment')!.at(i) as unknown[]).at(-1) as number

const verdictButton = (w: ReturnType<typeof mount>, label: string) => w.findAll('[role=group] button').find((b) => b.text() === label)!

describe('GuideStopPanel', () => {
  it('records a verdict with the comment, and clears it when clicked again', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: false } })
    await w.find('textarea').setValue('needs a test')
    await verdictButton(w, 'Request changes').trigger('click')
    expect(args(w, 'decide', 0)).toEqual(['api', 'request_changes', 'needs a test'])

    await w.setProps({ stop: stop({ verdict: 'request_changes', comment: 'needs a test' }) })
    await verdictButton(w, 'Request changes').trigger('click')
    expect(args(w, 'decide', 1)).toEqual(['api', '', 'needs a test'])
  })

  it('saves an edited comment on blur on its own, leaving the stored verdict alone', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ verdict: 'approve' }), messages: [], agent: false } })
    await w.find('textarea').setValue('lgtm')
    await w.find('textarea').trigger('blur')
    expect(args(w, 'comment')).toEqual(['api', 'lgtm'])
    expect(w.emitted('decide')).toBeUndefined()
  })

  it('keeps what is being typed when the saved review reloads', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: false } })
    await w.find('textarea').setValue('Cap the wait')
    await w.setProps({ stop: stop({ comment: 'Ca' }) })
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('Cap the wait')

    await w.setProps({ stop: stop({ id: 'web', comment: 'other stop' }) })
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('other stop')
  })

  it('keeps a message typed while the previous one was sending', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true } })
    const box = () => w.findAll('textarea')[1]
    await box().setValue('first')
    await w.findAll('button').find((b) => b.text() === 'Send')!.trigger('click')
    const [body, done] = w.emitted('message')![0] as [string, (sent: boolean) => void]
    expect(body).toBe('first')
    await box().setValue('second')
    done(true)
    await w.vm.$nextTick()
    expect((box().element as HTMLTextAreaElement).value).toBe('second')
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
    expect(w.text()).not.toContain('Ask the agent')
    await w.find('[title="Show a.go:3–9"]').trigger('click')
    expect(w.emitted('focus')?.[0]).toEqual([stop().focus![0]])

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

  it('saves a typed comment under its own stop when the panel is replaced without a blur', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ verdict: 'approve' }), messages: [], agent: false } })
    await w.find('textarea').setValue('check the retry')
    w.unmount()
    expect(args(w, 'comment')).toEqual(['api', 'check the retry'])
  })

  it('follows a newer saved comment while untouched, and saves nothing it was not given', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    await w.setProps({ stop: stop({ comment: 'edited in another window' }) })
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('edited in another window')
    await w.find('textarea').trigger('blur')
    w.unmount()
    expect(w.emitted('comment')).toBeUndefined()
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

  it('keeps comment text whose save failed over the reloaded saved comment, and saves it on leaving', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    const box = w.find('textarea')
    await box.setValue('the text that failed')
    await box.trigger('blur')
    await w.setProps({ unsaved: { text: 'the text that failed', revision: revisionOf(w) } })
    await w.setProps({ stop: stop({ comment: 'old' }) })
    expect((box.element as HTMLTextAreaElement).value).toBe('the text that failed')
    w.unmount()
    expect(args(w, 'comment', -1)).toEqual(['api', 'the text that failed'])
  })

  it('keeps the text when the same save fails twice', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    const box = w.find('textarea')
    await box.setValue('again')
    await box.trigger('blur')
    await w.setProps({ unsaved: { text: 'again', revision: revisionOf(w) } })
    await box.trigger('blur')
    await w.setProps({ unsaved: { text: 'again', revision: revisionOf(w, 1) }, stop: stop({ comment: 'old' }) })
    expect((box.element as HTMLTextAreaElement).value).toBe('again')
  })

  it('keeps text typed after a save when that save fails', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    const box = w.find('textarea')
    await box.setValue('first')
    await box.trigger('blur')
    expect(args(w, 'comment')).toEqual(['api', 'first'])
    await box.setValue('first and more')
    await w.setProps({ unsaved: { text: 'first', revision: revisionOf(w) } })
    expect((box.element as HTMLTextAreaElement).value).toBe('first and more')
    w.unmount()
    expect(args(w, 'comment', -1)).toEqual(['api', 'first and more'])
  })

  it('keeps a later sent comment when an earlier save fails after it', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    const box = w.find('textarea')
    await box.setValue('A')
    await box.trigger('blur')
    await box.setValue('B')
    await box.trigger('blur')
    await w.setProps({ unsaved: { text: 'A', revision: revisionOf(w, 0) } })
    expect((box.element as HTMLTextAreaElement).value).toBe('B')
    // B saves: the page drops the failure and the reload carries B.
    await w.setProps({ unsaved: undefined, stop: stop({ comment: 'B' }) })
    const comments = w.emitted('comment')!
    w.unmount()
    // Nothing left to save: leaving doesn't send A back.
    expect(comments).toHaveLength(2)
  })

  it('retries a failed save from a remounted box still showing its text, and flushes on demand', async () => {
    // The box remounted on its stop with the optimistic text; the earlier panel's save fails after that.
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'left behind' }), messages: [], agent: false } })
    await w.setProps({ unsaved: { text: 'left behind', revision: -1 } })
    ;(w.vm as unknown as { flush: () => void }).flush()
    expect(args(w, 'comment')).toEqual(['api', 'left behind'])
  })

  it('hands an unsent message to the guide and shows it again when the stop is reopened', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true } })
    await w.find('[aria-label="Message to the agent"]').setValue('Why the retry?')
    const kept = w.emitted('update:draft')!.at(-1)![0] as string
    expect(kept).toBe('Why the retry?')
    w.unmount()

    const back = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true, draft: kept } })
    expect((back.find('[aria-label="Message to the agent"]').element as HTMLTextAreaElement).value).toBe('Why the retry?')
  })

  it('empties a remounted box when the message it still shows was sent from the earlier panel', async () => {
    const box = (w: ReturnType<typeof mount>) => (w.find('[aria-label="Message to the agent"]').element as HTMLTextAreaElement).value
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true, draft: 'Why the retry?' } })
    await w.setProps({ draft: undefined })
    expect(box(w)).toBe('')

    const edited = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: true, draft: 'Why the retry?' } })
    await edited.find('[aria-label="Message to the agent"]').setValue('And the timeout?')
    await edited.setProps({ draft: undefined })
    expect(box(edited)).toBe('And the timeout?')
  })
})
