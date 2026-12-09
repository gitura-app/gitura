import { describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'
import { ListMCPSignIns, RevokeMCPSignIn } from '@/api/mcp'

vi.mock('@/bindings/app/internal/app/app', async (importOriginal) => {
  const real = await importOriginal<Record<string, unknown>>()
  return Object.fromEntries(Object.keys(real).map((name) => [name, vi.fn(async () => null)]))
})
vi.mock('@/lib/serverMode', () => ({ serverBuild: () => true, serverMode: () => true }))
vi.mock('@/api/preferences', () => ({
  GetIgnoredCommenters: vi.fn(async () => []),
  AddIgnoredCommenter: vi.fn(async () => {}),
  RemoveIgnoredCommenter: vi.fn(async () => {}),
  GetKeybindings: vi.fn(async () => ({})),
  SetKeybindings: vi.fn(async () => {}),
  GetAppearance: vi.fn(async () => ({ text_font: '', code_font: '', text_size: '', theme: '', effects: '' })),
  SetAppearance: vi.fn(async () => {}),
  GetToggles: vi.fn(async () => ({})),
  SetToggles: vi.fn(async () => {}),
}))
vi.mock('@/api/mcp', () => ({
  ListMCPSignIns: vi.fn(async () => [{ id: 4, client_name: 'Claude Code', created_at: '2026-12-09T10:00:00Z', last_used_at: '' }]),
  RevokeMCPSignIn: vi.fn(async () => {}),
}))

describe('SettingsPage agents', () => {
  it('lists signed-in agents and signs one out', async () => {
    const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
    await flushPromises()
    await wrapper.get('[role="tab"][id$="agents"]').trigger('mousedown', { button: 0 })
    await flushPromises()
    expect(wrapper.text()).toContain('Claude Code')
    expect(wrapper.text()).toContain('not used yet')

    await wrapper.get('[aria-label="Sign out Claude Code"]').trigger('click')
    await flushPromises()
    expect(RevokeMCPSignIn).toHaveBeenCalledWith(4)
    expect(ListMCPSignIns).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})
