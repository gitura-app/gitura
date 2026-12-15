import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'

const build = vi.hoisted(() => ({ server: false }))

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
vi.mock('@/api/mcp', () => ({ ListMCPSignIns: vi.fn(async () => []) }))
vi.mock('@/lib/serverBuild', () => ({ serverBuild: () => build.server }))
const push = vi.hoisted(() => ({
  GetPushKey: vi.fn(async () => ({ public_key: '' })),
  SubscribePush: vi.fn(async () => undefined),
  UnsubscribePush: vi.fn(async () => undefined),
}))
vi.mock('@/api/push', () => push)

function stubBrowserPush(json: PushSubscriptionJSON | null) {
  const sub = json && { endpoint: json.endpoint, toJSON: () => json }
  vi.stubGlobal('PushManager', class {})
  vi.stubGlobal('Notification', { permission: 'granted' })
  vi.stubGlobal('navigator', { ...navigator, serviceWorker: { getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }) } })
}

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
  push.SubscribePush.mockClear()
  push.GetPushKey.mockResolvedValue({ public_key: '' })
  build.server = false
})

async function openNotifications() {
  const wrapper = mount(SettingsPage, { attachTo: document.body, global: { stubs: { DialogTitle: true } } })
  await flushPromises()
  await wrapper.get('[role="tab"][id$="notifications"]').trigger('mousedown', { button: 0 })
  await flushPromises()
  return wrapper
}

describe('SettingsPage notifications', () => {
  it('shows the finished-commands toggle and no push row on the desktop', async () => {
    build.server = false
    const wrapper = await openNotifications()

    expect(wrapper.find('#toggle-notify_run-label').exists()).toBe(true)
    expect(wrapper.find('#push-label').exists()).toBe(false)
  })

  it('hides the finished-commands toggle and explains why push is off in the server build', async () => {
    build.server = true
    const wrapper = await openNotifications()

    expect(wrapper.find('#toggle-notify_inbox-label').exists()).toBe(true)
    expect(wrapper.find('#toggle-notify_run-label').exists()).toBe(false)
    expect(wrapper.find('#push-label').exists()).toBe(true)
    expect(wrapper.text()).toContain('Push notifications are off on this server.')
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('disabled')).toBeDefined()
    build.server = false
  })

  it('saves the browser\'s existing subscription for this user before showing push on', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key' })
    const json = { endpoint: 'https://push.example/1', keys: { p256dh: 'p', auth: 'a' } }
    stubBrowserPush(json)
    const wrapper = await openNotifications()

    expect(push.SubscribePush).toHaveBeenCalledWith(json)
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('true')
  })

  it('keeps push off and saves nothing when the browser has no subscription', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key' })
    stubBrowserPush(null)
    const wrapper = await openNotifications()

    expect(push.SubscribePush).not.toHaveBeenCalled()
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('false')
  })
})
