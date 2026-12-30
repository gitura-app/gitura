import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent, h } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import App from './App.vue'
import { useAuth } from '@/composables/useAuth'
import { proposalEdits } from '@/composables/useProposals'
import swSource from '../public/sw.js?raw'

const listOpenPRs = vi.fn()
const isFocused = vi.fn(() => Promise.resolve(false))
const quit = vi.fn()
const takeLaunch = vi.fn((): Promise<unknown> => Promise.resolve(null))
const onEvent = vi.hoisted(() => vi.fn())
const build = vi.hoisted(() => ({ server: false }))

const signedIn = vi.hoisted(() => ({ login: 'me' }))
vi.mock('@/bindings/app/internal/app/desktop', () => ({
  IsFocused: () => isFocused(),
  TakeLaunch: () => takeLaunch(),
}))
vi.mock('@/lib/platform/serverBuild', () => ({ serverBuild: () => build.server }))
const logout = vi.hoisted(() => vi.fn(async () => undefined))
vi.mock('@/api/auth', () => ({
  GetAuthState: () => Promise.resolve({ is_authenticated: true, login: signedIn.login, avatar_url: '' }),
  Logout: logout,
}))
vi.mock('@/api/preferences', () => ({ GetKeybindings: () => Promise.resolve({}), GetIgnoredPRs: () => Promise.resolve([]) }))

vi.mock('@/api/pr', () => ({ ListOpenPRs: (...args: unknown[]) => listOpenPRs(...args), PRStatuses: async () => ({ prs: [] }) }))
vi.mock('@/api/proposals', () => ({ ListProposals: async () => [] }))

const push = vi.hoisted(() => ({
  GetPushKey: vi.fn(async (_endpoint?: string) => ({ public_key: 'key', subscribed: false })),
  SubscribePush: vi.fn(async () => undefined),
  UnsubscribePush: vi.fn(async () => undefined),
}))
vi.mock('@/api/push', () => push)

vi.mock('@/api/inbox', () => ({ CountOpenInboxItems: () => Promise.resolve(0) }))
vi.mock('@/api/guide', () => ({ ImportGuide: vi.fn(), TakeGuideOpen: () => Promise.resolve('') }))
vi.mock('@/api/grill', () => ({ TakeGrillOpen: () => Promise.resolve(''), ListGrills: () => Promise.resolve([]) }))

vi.mock('@wailsio/runtime', () => ({
  Application: { Quit: () => quit() },
  Browser: { OpenURL: vi.fn() },
  Events: { On: (...args: unknown[]) => onEvent(...args) },
}))

const unsent = vi.hoisted(() => ({ count: 0 }))
// Stands in for the review view reporting the PR's state after a merge.
vi.mock('@/pages/PRReviewPage.vue', () => ({
  default: defineComponent({
    props: { prItem: { type: Object, required: true }, tab: String },
    emits: ['update-pr-meta', 'close-review'],
    setup(props, { emit, expose }) {
      expose({ draftsSettled: async () => {}, unsentCount: () => unsent.count })
      emit('update-pr-meta', { ...props.prItem, state: 'merged' })
      return () => h('button', { id: 'close-review', 'data-tab': props.tab, onClick: () => emit('close-review') }, 'review')
    },
  }),
}))

// Stands in for a guided review with unsent drafts: leaving waits until the reviewer chooses.
const leaving = vi.hoisted(() => ({ proceed: null as null | (() => void) }))
vi.mock('@/pages/GuidePage.vue', () => ({
  default: defineComponent({
    props: { guideId: { type: String, required: true } },
    setup(_, { expose }) {
      expose({ leave: (then: () => void) => (leaving.proceed = then) })
      return () => h('div', { id: 'guide' }, 'guide')
    },
  }),
}))

vi.mock('@/pages/GrillPage.vue', () => ({
  default: defineComponent({ props: { grillId: { type: String, required: true } }, setup: () => () => h('div', { id: 'grill' }, 'grill') }),
}))

vi.mock('@/pages/InboxPage.vue', () => ({ default: defineComponent({ setup: () => () => h('div', { id: 'inbox' }, 'inbox') }) }))

enableAutoUnmount(afterEach)

// TitleStrip is stubbed, so the PR list's title actions need their teleport target here.
beforeEach(() => {
  document.body.innerHTML = '<div id="title-strip-actions"></div>'
})

function pr(number: number) {
  return {
    number,
    title: `PR ${number}`,
    owner: 'o',
    repo: 'r',
    author_login: 'me',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    html_url: `https://github.com/o/r/pull/${number}`,
    is_draft: false,
    is_author: true,
    is_assignee: false,
    is_reviewer: false,
  }
}

describe('App PR list sync', () => {
  it('hides a PR merged in the review view, and refetches on return only once the list is a minute old', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    // Search still returns the merged PR, as GitHub's index lags behind merges.
    listOpenPRs.mockResolvedValue({ items: [pr(1), pr(2)] })
    const TitleStrip = defineComponent({ emits: ['back'], setup: (_, { emit }) => () => h('button', { id: 'back', onClick: () => emit('back') }) })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip } } })
    await flushPromises()
    const rows = () => wrapper.findAll('[role="list"] > li').map((r) => r.text())
    expect(rows()).toHaveLength(2)

    await wrapper.get('[role="list"] > li button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('review')

    await wrapper.get('#back').trigger('click')
    await flushPromises()

    expect(listOpenPRs).toHaveBeenCalledTimes(1)
    expect(rows()).toEqual([expect.stringContaining('PR 2')])

    await wrapper.get('[role="list"] > li button').trigger('click')
    await flushPromises()
    vi.advanceTimersByTime(60_000)
    await wrapper.get('#back').trigger('click')
    await flushPromises()

    expect(listOpenPRs).toHaveBeenCalledTimes(2)
    vi.useRealTimers()
  })
})

describe('App page motion', () => {
  it('brings a review in from below and the list back from above', async () => {
    takeLaunch.mockResolvedValue(null)
    listOpenPRs.mockResolvedValue({ items: [pr(1)] })
    const TitleStrip = defineComponent({ emits: ['back'], setup: (_, { emit }) => () => h('button', { id: 'back', onClick: () => emit('back') }) })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip } } })
    await flushPromises()
    const enter = () => wrapper.get('main > transition-stub').attributes('enteractiveclass')

    await wrapper.get('[role="list"] > li button').trigger('click')
    expect(enter()).toContain('slide-in-from-bottom-2')

    await wrapper.get('#back').trigger('click')
    expect(enter()).toContain('slide-in-from-top-2')
  })
})

describe('App leaving a review after merge', () => {
  beforeEach(() => takeLaunch.mockResolvedValue({ pr: pr(3) }))

  async function openLaunchedReview() {
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()
    onEvent.mock.calls.findLast(([name]) => name === 'launch')?.[1]({ data: null })
    await flushPromises()
    return wrapper
  }

  it('returns to the PR list', async () => {
    listOpenPRs.mockResolvedValue({ items: [pr(1)] })
    const wrapper = await openLaunchedReview()

    await wrapper.get('#close-review').trigger('click')
    await flushPromises()

    expect(wrapper.find('#close-review').exists()).toBe(false)
    expect(wrapper.find('[role="list"]').exists()).toBe(true)
    expect(quit).not.toHaveBeenCalled()
  })

  it('closes a --focus window', async () => {
    isFocused.mockResolvedValueOnce(true)
    const wrapper = await openLaunchedReview()

    await wrapper.get('#close-review').trigger('click')
    await flushPromises()

    expect(quit).toHaveBeenCalledOnce()
  })
})

describe('App leaving a review', () => {
  it('keeps the page when the open pull request is opened under another spelling of its name', async () => {
    listOpenPRs.mockResolvedValue({ items: [pr(1)] })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()
    await wrapper.get('[role="list"] > li button').trigger('click')
    await flushPromises()
    const page = wrapper.get('#close-review').element
    takeLaunch.mockResolvedValueOnce({ pr: { ...pr(1), owner: 'O', repo: 'R' } })
    onEvent.mock.calls.findLast(([name]) => name === 'launch')?.[1]({ data: null })
    await flushPromises()
    expect(takeLaunch).toHaveBeenCalled()
    expect(wrapper.get('#close-review').element).toBe(page)
  })

  it('asks before it drops comments that are not in the review yet', async () => {
    unsent.count = 2
    listOpenPRs.mockResolvedValue({ items: [pr(1)] })
    const TitleStrip = defineComponent({ emits: ['back'], setup: (_, { emit }) => () => h('button', { id: 'back', onClick: () => emit('back') }) })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip } } })
    await flushPromises()
    await wrapper.get('[role="list"] > li button').trigger('click')
    await flushPromises()
    const answer = async (label: string) => {
      await wrapper.get('#back').trigger('click')
      await flushPromises()
      expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('2 comments aren’t in your review yet')
      ;[...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find((b) => b.textContent === label)?.click()
      await flushPromises()
    }

    await answer('Stay')
    expect(wrapper.find('#close-review').exists()).toBe(true)
    await answer('Discard and continue')
    expect(wrapper.find('#close-review').exists()).toBe(false)
    unsent.count = 0
  })
})

describe('App leaving a guided review', () => {
  it('waits for the guide to settle its unsent drafts before changing the page', async () => {
    takeLaunch.mockResolvedValue({ guide_id: 'g1' })
    listOpenPRs.mockResolvedValue({ items: [] })
    const TitleStrip = defineComponent({ emits: ['back'], setup: (_, { emit }) => () => h('button', { id: 'back', onClick: () => emit('back') }) })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip, GuideListPage: true } } })
    await flushPromises()
    onEvent.mock.calls.findLast(([name]) => name === 'launch')?.[1]({ data: null })
    await flushPromises()
    expect(wrapper.find('#guide').exists()).toBe(true)

    await wrapper.get('#back').trigger('click')
    await flushPromises()
    expect(wrapper.find('#guide').exists()).toBe(true)

    leaving.proceed?.()
    await flushPromises()
    expect(wrapper.find('#guide').exists()).toBe(false)
  })
})

describe('App in the server build', () => {
  it('calls no Wails binding or runtime at mount', async () => {
    build.server = true
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    isFocused.mockClear()
    takeLaunch.mockClear()
    onEvent.mockClear()
    listOpenPRs.mockResolvedValue({ items: [pr(1)] })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()

    expect(wrapper.findAll('[role="list"] > li')).toHaveLength(1)
    expect(isFocused).not.toHaveBeenCalled()
    expect(takeLaunch).not.toHaveBeenCalled()
    expect(onEvent).not.toHaveBeenCalled()
    wrapper.unmount()
    vi.unstubAllGlobals()
    build.server = false
  })
})

describe('App and push in the server build', () => {
  const unsubscribe = vi.fn(async () => true)
  let onMessage: ((e: MessageEvent<unknown>) => void) | undefined
  const endpoint = 'https://push.example/1'

  function stubPush(has: boolean) {
    const sub = has ? { endpoint, unsubscribe } : null
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    vi.stubGlobal('PushManager', class {})
    vi.stubGlobal('Notification', { permission: 'granted' })
    vi.stubGlobal('navigator', {
      ...navigator,
      serviceWorker: {
        getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }),
        addEventListener: (_: string, fn: (e: MessageEvent<unknown>) => void) => (onMessage = fn),
      },
    })
  }

  async function mountApp() {
    build.server = true
    listOpenPRs.mockResolvedValue({ items: [] })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()
    return wrapper
  }

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.clearAllMocks()
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: false })
    build.server = false
  })

  it('unsubscribes the browser when its subscription belongs to another account, and saves nothing', async () => {
    stubPush(true)
    await mountApp()

    expect(push.GetPushKey).toHaveBeenCalledWith(endpoint)
    expect(unsubscribe).toHaveBeenCalled()
    expect(push.SubscribePush).not.toHaveBeenCalled()
  })

  it('keeps the signed-in user\'s own subscription', async () => {
    stubPush(true)
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: true })
    await mountApp()

    expect(unsubscribe).not.toHaveBeenCalled()
    expect(push.SubscribePush).not.toHaveBeenCalled()
  })

  it('asks nothing when the browser has no subscription', async () => {
    stubPush(false)
    await mountApp()

    expect(push.GetPushKey).not.toHaveBeenCalled()
  })

  it('turns push off for this browser before signing out', async () => {
    stubPush(true)
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: true })
    const wrapper = await mountApp()
    wrapper.findComponent({ name: 'SideRail' }).vm.$emit('logout')
    await flushPromises()

    expect(push.UnsubscribePush).toHaveBeenCalledWith(endpoint)
    expect(unsubscribe).toHaveBeenCalled()
    expect(push.UnsubscribePush.mock.invocationCallOrder[0]).toBeLessThan(logout.mock.invocationCallOrder[0])
  })

  it('signs out even when turning push off fails', async () => {
    stubPush(true)
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: true })
    push.UnsubscribePush.mockRejectedValueOnce(new Error('offline'))
    const wrapper = await mountApp()
    wrapper.findComponent({ name: 'SideRail' }).vm.$emit('logout')
    await flushPromises()

    expect(unsubscribe).toHaveBeenCalled()
    expect(logout).toHaveBeenCalled()
  })

  it('keeps the browser\'s subscription when push is off on the server', async () => {
    stubPush(true)
    push.GetPushKey.mockResolvedValue({ public_key: '', subscribed: false })
    await mountApp()

    expect(unsubscribe).not.toHaveBeenCalled()
  })

  it('signs out when turning push off hangs', async () => {
    stubPush(true)
    push.GetPushKey.mockResolvedValue({ public_key: 'key', subscribed: true })
    push.UnsubscribePush.mockReturnValueOnce(new Promise(() => {}))
    const wrapper = await mountApp()
    vi.useFakeTimers()
    try {
      wrapper.findComponent({ name: 'SideRail' }).vm.$emit('logout')
      await vi.advanceTimersByTimeAsync(2900)
      expect(logout).not.toHaveBeenCalled()
      await vi.advanceTimersByTimeAsync(100)
      expect(logout).toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })

  it('answers the service worker\'s ping on its port', async () => {
    stubPush(false)
    await mountApp()
    const channel = new MessageChannel()
    const answered = new Promise((resolve) => (channel.port1.onmessage = resolve))
    onMessage?.(new MessageEvent('message', { data: { type: 'ping' }, ports: [channel.port2] }))

    await expect(answered).resolves.toBeDefined()
    channel.port1.close()
  })
})

describe('App opening a notification in the server build', () => {
  it.each([
    ['inbox:', '#inbox'],
    ['review:g1', '#guide'],
    ['grill:r1', '#grill'],
  ])('opens what ?notice=%s names and drops the param', async (notice, page) => {
    build.server = true
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    listOpenPRs.mockResolvedValue({ items: [] })
    history.replaceState(null, '', `/?notice=${encodeURIComponent(notice)}`)
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true, GuideListPage: true, GrillListPage: true } } })
    await flushPromises()

    expect(wrapper.find(page).exists()).toBe(true)
    expect(location.search).toBe('')
    wrapper.unmount()
    vi.unstubAllGlobals()
    build.server = false
  })
})

describe('App signing in as someone else', () => {
  it('drops the replies the last account was writing, and keeps them for the same one', async () => {
    listOpenPRs.mockResolvedValue({ items: [] })
    mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()
    const edit = { at: 'a', pr: 'o/r#1', thread_id: 1, body: 'mine' }
    proposalEdits.p1 = edit
    await useAuth().refreshAuthState()
    await flushPromises()
    expect(proposalEdits.p1).toEqual(edit)

    signedIn.login = 'other'
    await useAuth().refreshAuthState()
    await flushPromises()
    expect(proposalEdits).toEqual({})
    signedIn.login = 'me'
    await useAuth().refreshAuthState()
  })
})

describe('App opening proposed replies', () => {
  it('opens the pull request a clicked desktop notification names on its conversation', async () => {
    listOpenPRs.mockResolvedValue({ items: [] })
    takeLaunch.mockResolvedValue({ pr: pr(3), proposals: true })
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()
    onEvent.mock.calls.findLast(([name]) => name === 'launch')?.[1]({ data: null })
    await flushPromises()

    expect(wrapper.get('#close-review').attributes('data-tab')).toBe('conversation')
    takeLaunch.mockResolvedValue(null)
  })

  it('opens the pull request ?notice=proposal: names on its conversation', async () => {
    build.server = true
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    listOpenPRs.mockResolvedValue({ items: [] })
    history.replaceState(null, '', `/?notice=${encodeURIComponent('proposal:acme/web#7')}`)
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true, GuideListPage: true, GrillListPage: true } } })
    await flushPromises()

    expect(wrapper.get('#close-review').attributes('data-tab')).toBe('conversation')
    expect(location.search).toBe('')
    wrapper.unmount()
    vi.unstubAllGlobals()
    build.server = false
  })
})

describe('App pull request casing', () => {
  it('takes a PR merged under another spelling of its name off the list', async () => {
    build.server = true
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    listOpenPRs.mockResolvedValue({ items: [pr(1), pr(2)] })
    history.replaceState(null, '', `/?pr=${encodeURIComponent('O/R#1')}`)
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true, PRSearchDialog: true } } })
    await flushPromises()
    const page = wrapper.get('#close-review').element
    wrapper.getComponent({ name: 'PRSearchDialog' }).vm.$emit('open-review', { owner: 'o', repo: 'r', number: 1, title: '' })
    await flushPromises()
    expect(wrapper.get('#close-review').element).toBe(page)

    await wrapper.get('#close-review').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[role="list"] > li').map((r) => r.text())).toEqual([expect.stringContaining('PR 2')])
    wrapper.unmount()
    vi.unstubAllGlobals()
    history.replaceState(null, '', '/')
    build.server = false
  })
})

describe('App opened on a pull request in the server build', () => {
  it('shows the pull request ?pr= names', async () => {
    build.server = true
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    listOpenPRs.mockResolvedValue({ items: [] })
    history.replaceState(null, '', `/?pr=${encodeURIComponent('acme/web#7')}`)
    const wrapper = mount(App, { global: { stubs: { SideRail: true, TitleStrip: true, GuideListPage: true, GrillListPage: true } } })
    await flushPromises()

    expect(wrapper.find('#close-review').exists()).toBe(true)
    wrapper.unmount()
    vi.unstubAllGlobals()
    history.replaceState(null, '', '/')
    build.server = false
  })
})

describe('service worker opening a notification', () => {
  it('opens a new window instead of navigating a tab that didn\'t answer the ping', async () => {
    vi.useFakeTimers()
    try {
      const listeners: Record<string, (e: unknown) => void> = {}
      const silent = { postMessage: vi.fn(), navigate: vi.fn(), focus: vi.fn() }
      const openWindow = vi.fn(async () => null)
      const self = {
        addEventListener: (name: string, fn: (e: unknown) => void) => (listeners[name] = fn),
        clients: { matchAll: async () => [silent], openWindow },
      }
      new Function('self', swSource)(self)
      let done: Promise<unknown> = Promise.resolve()
      listeners.notificationclick?.({
        notification: { close: vi.fn(), data: { kind: 'inbox', id: 'i1' } },
        waitUntil: (p: Promise<unknown>) => (done = p),
      })
      await vi.advanceTimersByTimeAsync(300)
      await done

      expect(silent.navigate).not.toHaveBeenCalled()
      expect(openWindow).toHaveBeenCalledWith('/?notice=' + encodeURIComponent('inbox:i1'))
    } finally {
      vi.useRealTimers()
    }
  })
})
