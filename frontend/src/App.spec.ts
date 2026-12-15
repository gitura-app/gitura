import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import App from './App.vue'

const listOpenPRs = vi.fn()
const isFocused = vi.fn(() => Promise.resolve(false))
const quit = vi.fn()
const takeLaunch = vi.fn((): Promise<unknown> => Promise.resolve(null))
const onEvent = vi.hoisted(() => vi.fn())
const build = vi.hoisted(() => ({ server: false }))

vi.mock('@/bindings/app/internal/app/app', () => ({
  IsFocused: () => isFocused(),
  TakeLaunch: () => takeLaunch(),
}))
vi.mock('@/lib/serverBuild', () => ({ serverBuild: () => build.server }))
vi.mock('@/api/auth', () => ({
  GetAuthState: () => Promise.resolve({ is_authenticated: true, login: 'me', avatar_url: '' }),
}))
vi.mock('@/api/preferences', () => ({ GetKeybindings: () => Promise.resolve({}), GetIgnoredPRs: () => Promise.resolve([]) }))

vi.mock('@/api/pr', () => ({ ListOpenPRs: (...args: unknown[]) => listOpenPRs(...args) }))

const subscribePush = vi.hoisted(() => vi.fn(async () => undefined))
vi.mock('@/api/push', () => ({ SubscribePush: subscribePush }))

vi.mock('@/api/inbox', () => ({ CountOpenInboxItems: () => Promise.resolve(0) }))
vi.mock('@/api/guide', () => ({ ImportGuide: vi.fn(), TakeGuideOpen: () => Promise.resolve('') }))
vi.mock('@/api/grill', () => ({ TakeGrillOpen: () => Promise.resolve(''), ListGrills: () => Promise.resolve([]) }))

vi.mock('@wailsio/runtime', () => ({
  Application: { Quit: () => quit() },
  Browser: { OpenURL: vi.fn() },
  Events: { On: (...args: unknown[]) => onEvent(...args) },
}))

// Stands in for the review view reporting the PR's state after a merge.
vi.mock('@/pages/PRReviewPage.vue', () => ({
  default: defineComponent({
    props: { prItem: { type: Object, required: true } },
    emits: ['update-pr-meta', 'close-review'],
    setup(props, { emit }) {
      emit('update-pr-meta', { ...props.prItem, state: 'merged' })
      return () => h('button', { id: 'close-review', onClick: () => emit('close-review') }, 'review')
    },
  }),
}))

// Stands in for a guided review with unsent drafts: leaving waits until the reviewer chooses.
const leaving = vi.hoisted(() => ({ then: null as null | (() => void) }))
vi.mock('@/pages/GuidePage.vue', () => ({
  default: defineComponent({
    props: { guideId: { type: String, required: true } },
    setup(_, { expose }) {
      expose({ leave: (then: () => void) => (leaving.then = then) })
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

    leaving.then?.()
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

describe('App claiming push in the server build', () => {
  function stubPush(json: PushSubscriptionJSON | null) {
    const sub = json && { toJSON: () => json }
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    vi.stubGlobal('PushManager', class {})
    vi.stubGlobal('Notification', { permission: 'granted' })
    vi.stubGlobal('navigator', { ...navigator, serviceWorker: { getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }), addEventListener() {} } })
  }

  afterEach(() => {
    vi.unstubAllGlobals()
    subscribePush.mockClear()
    build.server = false
  })

  it('saves the browser\'s existing subscription for the signed-in user', async () => {
    build.server = true
    const json = { endpoint: 'https://push.example/1', keys: { p256dh: 'p', auth: 'a' } }
    stubPush(json)
    listOpenPRs.mockResolvedValue({ items: [] })
    mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()

    expect(subscribePush).toHaveBeenCalledWith(json)
  })

  it('saves nothing when the browser has no subscription', async () => {
    build.server = true
    stubPush(null)
    listOpenPRs.mockResolvedValue({ items: [] })
    mount(App, { global: { stubs: { SideRail: true, TitleStrip: true } } })
    await flushPromises()

    expect(subscribePush).not.toHaveBeenCalled()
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
