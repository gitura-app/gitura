import { describe, it, expect, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import SettingsAgents, { useSettingsAgents } from './SettingsAgents.vue'
import SettingsCommands, { useSettingsCommands } from './SettingsCommands.vue'
import SettingsCommenters, { useSettingsCommenters } from './SettingsCommenters.vue'

vi.mock('@/bindings/app/internal/app/desktop', () => ({
  GetCommands: vi.fn(async () => [{ name: 'fix', command: 'echo' }]),
  GetDefaultCommands: vi.fn(async () => ({})),
  RemoveCommand: vi.fn(async () => { throw new Error('db: disk full') }),
}))
vi.mock('@/api/preferences', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  GetIgnoredCommenters: vi.fn(async () => [{ login: 'bot' }]),
  RemoveIgnoredCommenter: vi.fn(async () => { throw new Error('db: disk full') }),
}))
vi.mock('@/api/mcp', () => ({
  ListMCPSignIns: vi.fn(async () => [{ id: 4, client_name: 'Claude Code', created_at: '2026-12-09T10:00:00Z', last_used_at: '' }]),
  RevokeMCPSignIn: vi.fn(async () => { throw new Error('db: disk full') }),
}))

describe('settings lists', () => {
  it('keeps a command it could not remove, and says why', async () => {
    const state = useSettingsCommands(() => {})
    await state.load()
    const w = mount(SettingsCommands, { props: { state, bursts: {} } })
    await w.get('[aria-label="Remove command fix"]').trigger('click')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toBe('Could not remove the command: disk full')
    expect(w.find('[aria-label="Remove command fix"]').exists()).toBe(true)
  })

  it('keeps a commenter it could not remove, and says why', async () => {
    const state = useSettingsCommenters()
    await state.load()
    const w = mount(SettingsCommenters, { props: { state } })
    await w.get('[aria-label="Remove bot from ignored commenters"]').trigger('click')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toBe('Could not remove the commenter: disk full')
    expect(w.text()).toContain('bot')
  })

  it('still says why a sign-out failed once the list has reloaded', async () => {
    const state = useSettingsAgents()
    await state.loadSignIns()
    const w = mount(SettingsAgents, { props: { state } })
    await w.get('[aria-label="Sign out Claude Code"]').trigger('click')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toBe('Could not sign out the agent: disk full')
  })
})
