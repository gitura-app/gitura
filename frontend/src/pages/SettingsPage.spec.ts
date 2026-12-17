import { describe, it, expect, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'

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
    const button = () => wrapper.get('[aria-label="Change shortcut for Previous file"]')

    await button().trigger('click')
    await button().trigger('keydown', { key: 'x' })
    await button().trigger('click')
    expect(button().classes()).toContain('wow-glow')

    saves.shift()?.()
    await flushPromises()
    expect(button().classes()).toContain('wow-glow')
    wrapper.unmount()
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
