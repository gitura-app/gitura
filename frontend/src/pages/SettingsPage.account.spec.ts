import { describe, it, expect, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'
import { DeleteAccount } from '@/api/account'
import { setEmbedded } from '@/lib/platform/embedded'
import * as bindings from '@/bindings/app/internal/app/desktop'

vi.mock('@/bindings/app/internal/app/desktop', async (importOriginal) => {
  const real = await importOriginal<Record<string, unknown>>()
  return Object.fromEntries(Object.keys(real).map((name) => [name, vi.fn(async () => null)]))
})
vi.mock('@/api/preferences', () => ({
  GetIgnoredCommenters: vi.fn(async () => []),
  GetKeybindings: vi.fn(async () => ({})),
  GetAppearance: vi.fn(async () => ({ text_font: '', code_font: '', text_size: '', theme: '', effects: '' })),
  GetToggles: vi.fn(async () => ({})),
}))
vi.mock('@/lib/platform/serverBuild', () => ({ serverBuild: () => true }))
vi.mock('@/api/account', () => ({ DeleteAccount: vi.fn(async () => {}) }))

describe('SettingsPage account', () => {
  it('deletes the account only once the user confirms', async () => {
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    await wrapper.get('[role="tab"][id$="account"]').trigger('mousedown', { button: 0 })
    await flushPromises()

    await wrapper.findAll('button').find((b) => b.text() === 'Delete account')?.trigger('click')
    await flushPromises()
    expect(DeleteAccount).not.toHaveBeenCalled()

    const confirm = [...document.body.querySelectorAll('button')].find((b) => b.textContent?.includes('Delete my account'))
    confirm?.click()
    await flushPromises()
    expect(DeleteAccount).toHaveBeenCalledOnce()
    expect(assign).toHaveBeenCalledWith('/')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('calls no desktop binding and leaves out the commands and project folders', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()

    const tabs = wrapper.findAll('[role="tab"]').map((t) => t.attributes('id') ?? '')
    expect(tabs.some((id) => id.endsWith('account'))).toBe(true)
    expect(tabs.some((id) => id.endsWith('commands') || id.endsWith('projects'))).toBe(false)
    for (const fn of Object.values(bindings)) expect(fn).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('leaves out the account and agents where another program shows the page', async () => {
    setEmbedded(true)
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()

    const tabs = wrapper.findAll('[role="tab"]').map((t) => t.attributes('id') ?? '')
    expect(tabs.some((id) => id.endsWith('account') || id.endsWith('agents'))).toBe(false)
    for (const fn of Object.values(bindings)) expect(fn).not.toHaveBeenCalled()
    wrapper.unmount()
    setEmbedded(false)
  })
})
