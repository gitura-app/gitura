import { describe, it, expect, beforeEach, afterEach, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import MarkdownBody from './MarkdownBody.vue'

const copyText = vi.hoisted(() => vi.fn<(text: string) => Promise<void>>())
vi.mock('@/lib/platform/openExternal', () => ({ copyText }))

type DocumentEventName = Parameters<Document['addEventListener']>[0]

const countClickEvents = (calls: unknown[][]): number => {
  let clickCount = 0

  for (const call of calls) {
    const [eventName] = call as [DocumentEventName, ...unknown[]]
    if (eventName === 'click') {
      clickCount += 1
    }
  }

  return clickCount
}

describe('MarkdownBody', () => {
  let addSpy: ReturnType<typeof vi.spyOn>
  let removeSpy: ReturnType<typeof vi.spyOn>

  beforeEach(() => {
    addSpy = vi.spyOn(document, 'addEventListener')
    removeSpy = vi.spyOn(document, 'removeEventListener')
  })

  afterEach(() => {
    addSpy.mockRestore()
    removeSpy.mockRestore()
  })

  it('registers exactly one document click listener and removes it on unmount', async () => {
    const wrapper = mount(MarkdownBody, {
      props: {
        content: '```ts\nconsole.log("a")\n```\n\n```ts\nconsole.log("b")\n```',
        runCommands: [
          { name: 'cmd-a', command: 'cmd-a {{instructions}}' },
          { name: 'cmd-b', command: 'cmd-b {{instructions}}' },
        ],
      },
    })

    await wrapper.vm.$nextTick()

    expect(countClickEvents(addSpy.mock.calls as unknown[][])).toBe(1)

    await wrapper.setProps({
      content: '```ts\nconsole.log("c")\n```\n\n```ts\nconsole.log("d")\n```',
    })
    await wrapper.vm.$nextTick()

    expect(countClickEvents(addSpy.mock.calls as unknown[][])).toBe(1)

    wrapper.unmount()

    expect(countClickEvents(removeSpy.mock.calls as unknown[][])).toBe(1)
  })

  it('copies a code block through copyText', async () => {
    copyText.mockResolvedValue()
    const wrapper = mount(MarkdownBody, { props: { content: '```ts\nconsole.log("a")\n```' } })
    await wrapper.vm.$nextTick()

    await wrapper.get('button.copy-btn').trigger('click')

    expect(copyText).toHaveBeenCalledOnce()
  })

  it('opens the run menu of a block, moves with the arrows and closes on Escape', async () => {
    const onRunCode = vi.fn()
    const wrapper = mount(MarkdownBody, {
      attachTo: document.body,
      props: {
        content: '- step\n\n  ```sh\n  ls\n  ```',
        runCommands: [{ name: 'a', command: 'a' }, { name: 'b', command: 'b' }],
        onRunCode,
      },
    })
    await wrapper.vm.$nextTick()
    const chevron = wrapper.get('.run-btn-chevron')
    const items = wrapper.findAll('[role="menuitem"]')
    expect(chevron.attributes('aria-expanded')).toBe('false')

    await chevron.trigger('click')
    expect(chevron.attributes('aria-expanded')).toBe('true')
    await chevron.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(items[0].element)
    await items[0].trigger('keydown', { key: 'ArrowUp' })
    expect(document.activeElement).toBe(items[1].element)

    await items[1].trigger('keydown', { key: 'Escape' })
    expect(chevron.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(chevron.element)

    await chevron.trigger('click')
    await items[1].trigger('click')
    expect(chevron.attributes('aria-expanded')).toBe('false')
    expect(onRunCode.mock.calls[0][0]).toBe('b')
    wrapper.unmount()
  })
})
