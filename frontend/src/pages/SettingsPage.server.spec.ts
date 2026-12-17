import { describe, it, expect, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'
import * as bindings from '@/bindings/app/internal/app/desktop'

vi.mock('@/bindings/app/internal/app/desktop', async (importOriginal) => {
  const real = await importOriginal<Record<string, unknown>>()
  const stubs: Record<string, unknown> = Object.fromEntries(Object.keys(real).map((name) => [name, vi.fn(async () => null)]))
  stubs.GetServerLink = vi.fn(async () => ({ url: '', signed_in: false }))
  stubs.ConnectServer = vi.fn(async (url: string) => ({ url, signed_in: true }))
  return stubs
})
vi.mock('@/api/preferences', () => ({
  GetIgnoredCommenters: vi.fn(async () => []),
  GetKeybindings: vi.fn(async () => ({})),
  GetAppearance: vi.fn(async () => ({ text_font: '', code_font: '', text_size: '', theme: '', effects: '' })),
  GetToggles: vi.fn(async () => ({})),
}))

async function openServerSection() {
  const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
  await flushPromises()
  await wrapper.get('[role="tab"][id$="server"]').trigger('mousedown', { button: 0 })
  await flushPromises()
  return wrapper
}

describe('SettingsPage server', () => {
  it('connects to the address typed, then shows the followed server and disconnects from it', async () => {
    const wrapper = await openServerSection()

    await wrapper.get('input[aria-label="Server address"]').setValue(' https://gitura.example.com ')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(bindings.ConnectServer).toHaveBeenCalledWith('https://gitura.example.com')
    expect(wrapper.text()).toContain('https://gitura.example.com')
    expect(wrapper.text()).toContain('Signed in.')

    vi.mocked(bindings.GetServerLink).mockResolvedValueOnce({ url: '', signed_in: false })
    await wrapper.findAll('button').find((b) => b.text() === 'Disconnect')?.trigger('click')
    await flushPromises()
    expect(bindings.DisconnectServer).toHaveBeenCalledOnce()
    expect(wrapper.find('input[aria-label="Server address"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('keeps a failed revocation’s message after disconnecting', async () => {
    vi.mocked(bindings.GetServerLink).mockResolvedValueOnce({ url: 'https://gitura.example.com', signed_in: true })
    vi.mocked(bindings.DisconnectServer).mockRejectedValueOnce(new Error('server: Signed out here, but couldn’t revoke the sign-in.'))
    const wrapper = await openServerSection()

    vi.mocked(bindings.GetServerLink).mockResolvedValueOnce({ url: '', signed_in: false })
    await wrapper.findAll('button').find((b) => b.text() === 'Disconnect')?.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Signed out here, but couldn’t revoke the sign-in.')
    wrapper.unmount()
  })

  it('offers to sign in again when the sign-in is gone, and shows why connecting failed', async () => {
    vi.mocked(bindings.GetServerLink).mockResolvedValueOnce({ url: 'https://gitura.example.com', signed_in: false })
    vi.mocked(bindings.ConnectServer).mockRejectedValueOnce(new Error('server: Couldn’t reach https://gitura.example.com.'))
    const wrapper = await openServerSection()

    await wrapper.findAll('button').find((b) => b.text() === 'Sign in again')?.trigger('click')
    await flushPromises()
    expect(bindings.ConnectServer).toHaveBeenLastCalledWith('https://gitura.example.com')
    expect(wrapper.get('[role="alert"]').text()).toBe('Couldn’t reach https://gitura.example.com.')
    wrapper.unmount()
  })
})
