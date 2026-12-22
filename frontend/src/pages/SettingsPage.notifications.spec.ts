import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import SettingsPage from './SettingsPage.vue'
import { useAuth } from '@/composables/useAuth'

const build = vi.hoisted(() => ({ server: false }))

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
vi.mock('@/api/mcp', () => ({ ListMCPSignIns: vi.fn(async () => []) }))
vi.mock('@/lib/platform/serverBuild', () => ({ serverBuild: () => build.server }))
const push = vi.hoisted(() => ({
  GetPushKey: vi.fn(async (_endpoint?: string) => ({ public_key: '', subscribed: false })),
  SubscribePush: vi.fn(async () => undefined),
  UnsubscribePush: vi.fn(async () => undefined),
}))
vi.mock('@/api/push', () => push)
const auth = vi.hoisted(() => ({
  GetAuthState: vi.fn(async () => ({ is_authenticated: true, login: 'me', avatar_url: '' })),
  Logout: vi.fn(async () => undefined),
}))
vi.mock('@/api/auth', () => auth)

const endpoint = 'https://push.example/1'
const json = { endpoint, keys: { p256dh: 'p', auth: 'a' } }

function stubBrowserPush(has: boolean, worker: Record<string, unknown> = {}) {
  const sub = has ? { endpoint, toJSON: () => json } : null
  vi.stubGlobal('PushManager', class {})
  vi.stubGlobal('Notification', { permission: 'granted', requestPermission: async () => 'granted' })
  vi.stubGlobal('navigator', { ...navigator, serviceWorker: { getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }), ...worker } })
}

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
  push.GetPushKey.mockResolvedValue({ public_key: '', subscribed: false })
  auth.GetAuthState.mockResolvedValue({ is_authenticated: true, login: 'me', avatar_url: '' })
  build.server = false
})

async function openNotifications() {
  await useAuth().refreshAuthState()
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
    expect(wrapper.get('#toggle-notify_proposal-label').text()).toBe('Proposed replies')
    expect(wrapper.find('#push-label').exists()).toBe(true)
    expect(wrapper.text()).toContain('Push notifications are off on this server.')
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('disabled')).toBeDefined()
    build.server = false
  })

  it('shows push on when the browser\'s subscription is the signed-in user\'s', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: true })
    stubBrowserPush(true)
    const wrapper = await openNotifications()

    expect(push.GetPushKey).toHaveBeenCalledWith(endpoint)
    expect(push.SubscribePush).not.toHaveBeenCalled()
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('true')
  })

  it('shows push off when the browser\'s subscription belongs to another account', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: false })
    stubBrowserPush(true)
    const wrapper = await openNotifications()

    expect(push.SubscribePush).not.toHaveBeenCalled()
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('false')
  })

  it('keeps push off when the browser has no subscription', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: false })
    stubBrowserPush(false)
    const wrapper = await openNotifications()

    expect(push.GetPushKey).toHaveBeenCalledWith(undefined)
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('false')
  })

  it('subscribes only once the service worker is active', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: false })
    const subscribe = vi.fn(async () => ({ endpoint, toJSON: () => json }))
    let activate = () => {}
    const ready = new Promise((resolve) => (activate = () => resolve({ pushManager: { subscribe, getSubscription: async () => null } })))
    stubBrowserPush(false, { register: vi.fn(async () => ({ pushManager: { subscribe: vi.fn() } })), ready })
    const wrapper = await openNotifications()
    await wrapper.get('[aria-labelledby="push-label"]').trigger('click')
    await flushPromises()

    expect(subscribe).not.toHaveBeenCalled()
    activate()
    await flushPromises()
    expect(subscribe).toHaveBeenCalled()
    expect(push.SubscribePush).toHaveBeenCalledWith(json)
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('true')
  })

  it('drops a subscription left from another account before subscribing', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: false })
    const order: string[] = []
    const stale = { unsubscribe: vi.fn(async () => (order.push('unsubscribe'), true)) }
    const subscribe = vi.fn(async () => (order.push('subscribe'), { endpoint, toJSON: () => json }))
    const ready = Promise.resolve({ pushManager: { subscribe, getSubscription: async () => stale } })
    stubBrowserPush(false, { register: vi.fn(async () => ({ pushManager: { subscribe: vi.fn() } })), ready })
    const wrapper = await openNotifications()
    await wrapper.get('[aria-labelledby="push-label"]').trigger('click')
    await flushPromises()

    expect(order).toEqual(['unsubscribe', 'subscribe'])
    expect(push.SubscribePush).toHaveBeenCalledWith(json)
  })

  it('drops the new subscription when another account signed in before it was saved', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: false })
    const created = { endpoint, toJSON: () => json, unsubscribe: vi.fn(async () => true) }
    let activate = () => {}
    const ready = new Promise((resolve) => (activate = () => resolve({ pushManager: { subscribe: async () => created, getSubscription: async () => null } })))
    stubBrowserPush(false, { register: vi.fn(async () => ({})), ready })
    const wrapper = await openNotifications()
    await wrapper.get('[aria-labelledby="push-label"]').trigger('click')
    await flushPromises()
    auth.GetAuthState.mockResolvedValue({ is_authenticated: true, login: 'other', avatar_url: '' })
    activate()
    await flushPromises()

    expect(created.unsubscribe).toHaveBeenCalled()
    expect(push.SubscribePush).not.toHaveBeenCalled()
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('false')
  })

  it('turns off the browser\'s current subscription, not the one it loaded with', async () => {
    build.server = true
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: true })
    let current: { endpoint: string; unsubscribe: () => Promise<boolean> } = { endpoint, unsubscribe: vi.fn(async () => true) }
    stubBrowserPush(false, { getRegistration: async () => ({ pushManager: { getSubscription: async () => current } }) })
    const wrapper = await openNotifications()
    const replacement = { endpoint: 'https://push.example/2', unsubscribe: vi.fn(async () => true) }
    current = replacement
    await wrapper.get('[aria-labelledby="push-label"]').trigger('click')
    await flushPromises()

    expect(push.UnsubscribePush).toHaveBeenCalledWith(replacement.endpoint)
    expect(replacement.unsubscribe).toHaveBeenCalled()
    expect(wrapper.get('[aria-labelledby="push-label"]').attributes('aria-checked')).toBe('false')
  })
})
