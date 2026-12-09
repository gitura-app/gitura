import { describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'
import { DeleteAccount } from '@/api/account'

vi.mock('@/bindings/app/internal/app/app', async (importOriginal) => {
  const real = await importOriginal<Record<string, unknown>>()
  return Object.fromEntries(Object.keys(real).map((name) => [name, vi.fn(async () => null)]))
})
vi.mock('@/api/preferences', () => ({
  GetIgnoredCommenters: vi.fn(async () => []),
  GetKeybindings: vi.fn(async () => ({})),
  GetAppearance: vi.fn(async () => ({ text_font: '', code_font: '', text_size: '', theme: '', effects: '' })),
  GetToggles: vi.fn(async () => ({})),
}))
vi.mock('@/lib/serverMode', () => ({ serverBuild: () => true, serverMode: () => true }))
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
})
