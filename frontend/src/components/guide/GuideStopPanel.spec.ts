import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type * as model from '@/bindings/gitura/internal/model'
import GuideStopPanel from './GuideStopPanel.vue'

const stop = (s: Partial<model.GuideStop> = {}) =>
  ({ id: 'api', title: 'API', pr: 'acme/api#1', focus: [{ path: 'a.go', side: 'RIGHT', start_line: 3, end_line: 9 }], ...s }) as model.GuideStop

const verdictButton = (w: ReturnType<typeof mount>, label: string) => w.findAll('[role=group] button').find((b) => b.text() === label)!

describe('GuideStopPanel', () => {
  it('records a verdict with the comment, and clears it when clicked again', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop(), messages: [], agent: false } })
    await w.find('textarea').setValue('needs a test')
    await verdictButton(w, 'Request changes').trigger('click')
    expect(w.emitted('decide')?.[0]).toEqual(['api', 'request_changes', 'needs a test'])

    await w.setProps({ stop: stop({ verdict: 'request_changes', comment: 'needs a test' }) })
    await verdictButton(w, 'Request changes').trigger('click')
    expect(w.emitted('decide')?.[1]).toEqual(['api', '', 'needs a test'])
  })

  it('saves an edited comment on blur on its own, leaving the stored verdict alone', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ verdict: 'approve' }), messages: [], agent: false } })
    await w.find('textarea').setValue('lgtm')
    await w.find('textarea').trigger('blur')
    expect(w.emitted('comment')?.[0]).toEqual(['api', 'lgtm'])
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
    expect(w.emitted('comment')?.[0]).toEqual(['api', 'check the retry'])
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
    expect(w.emitted('decide')?.[0]).toEqual(['api', 'approve', ''])
  })

  it('keeps comment text whose save failed over the reloaded saved comment, and saves it on leaving', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    await w.setProps({ unsaved: 'the text that failed' })
    await w.setProps({ stop: stop({ comment: 'old' }) })
    expect((w.find('textarea').element as HTMLTextAreaElement).value).toBe('the text that failed')
    w.unmount()
    expect(w.emitted('comment')?.[0]).toEqual(['api', 'the text that failed'])
  })

  it('keeps text typed after a save when that save fails', async () => {
    const w = mount(GuideStopPanel, { props: { stop: stop({ comment: 'old' }), messages: [], agent: false } })
    const box = w.find('textarea')
    await box.setValue('first')
    await box.trigger('blur')
    expect(w.emitted('comment')?.[0]).toEqual(['api', 'first'])
    await box.setValue('first and more')
    await w.setProps({ unsaved: 'first' })
    expect((box.element as HTMLTextAreaElement).value).toBe('first and more')
    w.unmount()
    expect(w.emitted('comment')?.at(-1)).toEqual(['api', 'first and more'])
  })
})
