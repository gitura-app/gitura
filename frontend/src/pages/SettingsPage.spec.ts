import { describe, it, expect, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'
import { SetKeybindings, SetToggles } from '@/api/preferences'

const saves = vi.hoisted(() => [] as Array<() => void>)
vi.mock('@/bindings/app/internal/app/desktop', async (importOriginal) => {
  const real = await importOriginal<Record<string, unknown>>()
  const stubs = Object.fromEntries(Object.keys(real).map((name) => [name, vi.fn(async () => null)]))
  return stubs
})
vi.mock('@/api/preferences', () => ({
  GetIgnoredCommenters: vi.fn(async () => []),
  AddIgnoredCommenter: vi.fn(async () => {}),
  RemoveIgnoredCommenter: vi.fn(async () => {}),
  GetKeybindings: vi.fn(async () => ({})),
  // Each save waits until the test answers it, so it can answer after the recording restarted.
  SetKeybindings: vi.fn(() => new Promise<void>((resolve) => saves.push(resolve))),
  GetAppearance: vi.fn(async () => ({ text_font: '', code_font: '', text_size: '', theme: '', effects: '' })),
  SetAppearance: vi.fn(async () => {}),
  GetToggles: vi.fn(async () => ({})),
  SetToggles: vi.fn(async () => {}),
}))

describe('SettingsPage keybindings', () => {
  it('keeps a restarted recording when the earlier save answers late', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    await wrapper.get('[role="tab"][id$="keybindings"]').trigger('mousedown', { button: 0 })
    await flushPromises()
    const button = () => wrapper.get('[aria-label="Change shortcut for Leave a text field"]')

    await button().trigger('click')
    await button().trigger('keydown', { key: 'x', ctrlKey: true })
    await button().trigger('click')
    expect(button().classes()).toContain('wow-glow')

    saves.shift()?.()
    await flushPromises()
    expect(button().classes()).toContain('wow-glow')
    wrapper.unmount()
  })
})

describe('SettingsPage recording a shortcut', () => {
  it('takes any number of keys, saves them at once with Save and drops them with Cancel', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    await wrapper.get('[role="tab"][id$="keybindings"]').trigger('mousedown', { button: 0 })
    await flushPromises()
    vi.mocked(SetKeybindings).mockClear()
    const shortcut = wrapper.get<HTMLElement>('[aria-label="Change shortcut for Next file"]')
    const button = (label: string) => wrapper.findAll('button').find((b) => b.text() === label)
    const record = async () => {
      shortcut.element.focus()
      await shortcut.trigger('click')
      for (const key of ['x', 'y', 'z']) await shortcut.trigger('keydown', { key })
      await shortcut.trigger('keydown', { key: 'z', repeat: true })
    }

    expect(button('Cancel')).toBeUndefined()
    await record()
    expect(shortcut.text()).toContain('x y z …')
    // Tab goes on to Cancel and Save only when they follow the shortcut.
    expect(shortcut.element.nextElementSibling?.textContent).toBe('CancelSave')
    await button('Cancel')?.trigger('click')
    expect(button('Cancel')).toBeUndefined()
    expect(SetKeybindings).not.toHaveBeenCalled()

    await record()
    // Reached with Tab, a button keeps the recording going and gives focus back.
    button('Save')?.element.focus()
    await button('Save')?.trigger('click')
    expect(SetKeybindings).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ nextFile: 'x y z' }))
    saves.pop()?.()
    await flushPromises()
    expect(button('Save')).toBeUndefined()
    expect(document.activeElement).toBe(shortcut.element)
    wrapper.unmount()
  })

  it('saves only the removal when Backspace follows a key', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    await wrapper.get('[role="tab"][id$="keybindings"]').trigger('mousedown', { button: 0 })
    await flushPromises()
    vi.mocked(SetKeybindings).mockClear()
    vi.useFakeTimers()
    try {
      const shortcut = wrapper.get('[aria-label="Change shortcut for Next file"]')
      await shortcut.trigger('click')
      await shortcut.trigger('keydown', { key: 'x' })
      await shortcut.trigger('keydown', { key: 'Backspace' })
      await vi.advanceTimersByTimeAsync(1000)
      expect(SetKeybindings).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ nextFile: '' }))
    } finally {
      vi.useRealTimers()
      saves.pop()?.()
      await flushPromises()
      wrapper.unmount()
    }
  })
})

describe('SettingsPage on a phone', () => {
  it('shows the section list or one section, and the back button returns to the list', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    const nav = () => wrapper.get('nav[aria-label="Settings sections"]')
    const content = () => wrapper.get('[aria-label="Back to settings"]').element.closest('.flex-col')
    expect(nav().classes()).not.toContain('max-md:hidden')
    expect(content()?.classList).toContain('max-md:hidden')

    await wrapper.get('[role="tab"][id$="keybindings"]').trigger('click')
    expect(nav().classes()).toContain('max-md:hidden')
    expect(content()?.classList).not.toContain('max-md:hidden')

    await wrapper.get('[aria-label="Back to settings"]').trigger('click')
    expect(nav().classes()).not.toContain('max-md:hidden')
    wrapper.unmount()
  })
})

describe('SettingsPage window section', () => {
  it('saves Close to tray, off by default', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    await wrapper.get('[role="tab"][id$="window"]').trigger('mousedown', { button: 0 })
    await flushPromises()
    const toggle = wrapper.get('[aria-labelledby="toggle-close_to_tray-label"]')
    expect(toggle.attributes('aria-checked')).toBe('false')
    await toggle.trigger('click')
    await flushPromises()
    expect(SetToggles).toHaveBeenLastCalledWith(expect.objectContaining({ close_to_tray: true }))
    wrapper.unmount()
  })
})
