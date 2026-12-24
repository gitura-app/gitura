import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { h, KeepAlive, ref } from 'vue'
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import PRListPage from './PRListPage.vue'
import { usePRFilters } from '@/composables/usePRFilters'

function pr(owner: string, repo: string, number: number) {
  return {
    number,
    title: `${owner}/${repo} change`,
    owner,
    repo,
    author_login: 'me',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    html_url: `https://github.com/${owner}/${repo}/pull/${number}`,
    is_draft: false,
    is_author: true,
    is_assignee: false,
    is_reviewer: false,
  }
}

const listOpenPRs = vi.hoisted(() => vi.fn())
const statuses = vi.hoisted(() => vi.fn(async (): Promise<object> => ({ prs: [] })))
vi.mock('@/api/pr', () => ({ ListOpenPRs: listOpenPRs, PRStatuses: statuses }))
const listProposals = vi.hoisted(() => vi.fn(async (): Promise<object[]> => []))
vi.mock('@/api/proposals', () => ({ ListProposals: listProposals }))
const ignored = vi.hoisted(() => ({ list: [] as string[] }))
const ignorePR = vi.hoisted(() => vi.fn((entry: string) => Promise.resolve([entry])))
vi.mock('@/api/preferences', () => ({
  GetKeybindings: () => Promise.resolve({}),
  SetToggles: () => Promise.resolve(),
  GetIgnoredPRs: () => Promise.resolve(ignored.list),
  IgnorePR: ignorePR,
}))

enableAutoUnmount(afterEach)

// Refresh and the layout switch are teleported into the title strip, outside the page's own DOM.
const body = () => new DOMWrapper(document.body)
const refreshButton = () => body().get('button[aria-label="Refresh pull request list"]')

describe('PRListPage org filter', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="title-strip-actions"></div>'
    listOpenPRs.mockImplementation(() => Promise.resolve({ items: [pr('FmTod', 'app', 1), pr('FmTod2', 'config', 2)] }))
  })
  afterEach(() => {
    usePRFilters(() => {}).clearAllFilters()
  })

  it('treats a typed org name as picked, excluding orgs that share its prefix', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()
    expect(wrapper.findAll('li')).toHaveLength(2)

    const input = wrapper.get('input[aria-label="Filter by organisation"]')
    await input.trigger('focus')
    await input.setValue('fmtod')
    await input.trigger('blur')
    await flushPromises()

    const rows = wrapper.findAll('[role="list"] > li')
    expect(rows.map((r) => r.text())).toEqual([expect.stringContaining('FmTod/app')])
    expect((input.element as HTMLInputElement).value).toBe('FmTod')
  })

  it('keeps substring matching for partial org text', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()

    const input = wrapper.get('input[aria-label="Filter by organisation"]')
    await input.setValue('fmt')
    await input.trigger('blur')
    await flushPromises()

    expect(wrapper.findAll('[role="list"] > li')).toHaveLength(2)
  })

  it('applies review-view updates until search reflects them', async () => {
    const prUpdates = new Map([
      ['fmtod/app#1', { owner: 'FmTod', repo: 'app', number: 1, title: 'x', state: 'merged' }],
      ['fmtod2/config#2', { owner: 'FmTod2', repo: 'config', number: 2, title: 'Renamed', state: 'open' }],
      ['gone/repo#9', { owner: 'gone', repo: 'repo', number: 9, title: 'x', state: 'closed' }],
    ])
    const wrapper = mount(PRListPage, { props: { prUpdates }, attachTo: document.body })
    await flushPromises()

    expect(wrapper.findAll('[role="list"] > li').map((r) => r.text())).toEqual([expect.stringContaining('Renamed')])
    expect([...prUpdates.keys()]).toEqual(['fmtod/app#1', 'fmtod2/config#2'])
  })

  it('shows the skeleton on first load only and keeps the list on screen during a refresh', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    expect(wrapper.find('[aria-label="Loading pull requests"]').exists()).toBe(true)
    await flushPromises()

    listOpenPRs.mockReturnValueOnce(new Promise(() => {}))
    await refreshButton().trigger('click')

    expect(wrapper.find('[aria-label="Loading pull requests"]').exists()).toBe(false)
    expect(wrapper.findAll('[role="list"] > li')).toHaveLength(2)
  })

  it('keeps the error on screen while a retry is in flight', async () => {
    listOpenPRs.mockRejectedValueOnce(new Error('boom'))
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('boom')

    listOpenPRs.mockReturnValueOnce(new Promise(() => {}))
    await refreshButton().trigger('click')
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
  })

  it('marks each row and its title for the shell, and rings only the rows a refresh added or changed', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()
    const row = wrapper.get('[data-pr-key="FmTod/app#1"]')
    expect(row.element.tagName).toBe('LI')
    expect(row.get('[data-pr-title]').text()).toBe('FmTod/app change')
    expect(wrapper.find('.wow-ring').exists()).toBe(false)

    listOpenPRs.mockResolvedValueOnce({ items: [pr('FmTod', 'app', 1), { ...pr('FmTod2', 'config', 2), title: 'Renamed' }, pr('FmTod', 'app', 3)] })
    await refreshButton().trigger('click')
    await flushPromises()

    expect(wrapper.findAll('.wow-ring').map((r) => r.attributes('data-pr-key'))).toEqual(['FmTod2/config#2', 'FmTod/app#3'])
  })

  it('keeps the list when a refresh answers with an error', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()

    listOpenPRs.mockResolvedValueOnce({ items: [], error: 'rate limited', rate_limit_reset: '2026-01-01T00:10:00Z' })
    await refreshButton().trigger('click')
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('rate limit')
    expect(wrapper.findAll('[role="list"] > li')).toHaveLength(2)
  })

  it('holds refresh until the rate limit resets, counting down on the button', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()

    const reset = new Date(Date.now() + 90_000).toISOString()
    listOpenPRs.mockResolvedValueOnce({ items: [], error: 'rate limit exceeded', rate_limit_reset: reset })
    await refreshButton().trigger('click')
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toMatch(/Retry in 1:(29|30)/)
    expect(refreshButton().attributes()).toHaveProperty('disabled')
  })

  it('nests a stacked PR under its base PR in the tree layout, and lifts it out when the base is filtered away', async () => {
    const stacked = (number: number, base: string, head: string, author = 'me') =>
      ({ ...pr('FmTod', 'app', number), author_login: author, base_ref: base, head_ref: head, head_repo: 'FmTod/app' })
    listOpenPRs.mockResolvedValue({ items: [stacked(2, 'feat1', 'feat2'), stacked(9, 'main', 'other'), stacked(1, 'main', 'feat1', 'alice')] })
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()
    const order = () => wrapper.findAll('[role="list"] > li').map((r) => r.attributes('data-pr-key'))
    expect(order()).toEqual(['FmTod/app#2', 'FmTod/app#9', 'FmTod/app#1'])

    await body().get('[aria-label="PR list layout"] button[aria-pressed="false"]').trigger('click')
    expect(order()).toEqual(['FmTod/app#9', 'FmTod/app#1', 'FmTod/app#2'])
    expect(wrapper.get('[data-pr-key="FmTod/app#2"]').text()).toContain('stacked on #1')

    await wrapper.get('input[aria-label="Filter by PR author"]').setValue('me')
    expect(order()).toEqual(['FmTod/app#2', 'FmTod/app#9'])
    expect(wrapper.get('[data-pr-key="FmTod/app#2"]').text()).not.toContain('stacked on')

    await body().get('[aria-label="PR list layout"] button[aria-pressed="false"]').trigger('click')
    expect(order()).toEqual(['FmTod/app#2', 'FmTod/app#9'])
  })
  it('swaps the list for the filters on a phone, counting the filters that differ from the defaults', async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()
    const filtersButton = () => body().get('button[aria-pressed][aria-label^="Filters"]')
    const pane = () => wrapper.get('aside[aria-label="PR filters"]')
    const list = () => wrapper.get('main[aria-label="Pull request list"]')
    expect(pane().classes()).toContain('max-md:hidden')
    expect(list().classes()).not.toContain('max-md:hidden')
    expect(filtersButton().attributes('aria-label')).toBe('Filters')

    await filtersButton().trigger('click')
    expect(pane().classes()).not.toContain('max-md:hidden')
    expect(list().classes()).toContain('max-md:hidden')

    await wrapper.get('input[aria-label="Filter by PR author"]').setValue('me')
    await wrapper.get('button[aria-label="Include draft pull requests"]').trigger('click')
    expect(filtersButton().attributes('aria-label')).toBe('Filters, 2 changed')
  })
})

describe('PRListPage ignored pull requests', () => {
  beforeEach(() => {
    document.body.innerHTML = '<div id="title-strip-actions"></div>'
    listOpenPRs.mockResolvedValue({ items: [pr('acme', 'app', 1), pr('acme', 'app', 2), pr('acme', 'web', 3), pr('other', 'x', 4)] })
  })
  afterEach(() => {
    ignored.list = []
  })

  it('hides ignored repositories and pull requests, matching names in any case', async () => {
    ignored.list = ['Acme/App', 'acme/web#3']
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()

    expect(wrapper.findAll('[role="list"] > li').map((r) => r.text())).toEqual([expect.stringContaining('other/x #4')])
  })

  it("ignores a row's repository from its menu and saves it", async () => {
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()

    await wrapper.get('button[aria-label="Ignore acme/app#1 or its repository"]').trigger('click')
    await flushPromises()
    const item = body().findAll('[role="menuitem"]').find((i) => i.text() === 'Ignore acme/app')
    expect(item).toBeDefined()
    await item?.trigger('click')
    await flushPromises()

    expect(ignorePR).toHaveBeenLastCalledWith('acme/app')
    expect(wrapper.findAll('[role="list"] > li')).toHaveLength(2)
    expect(document.activeElement?.closest('[data-pr-key]')?.getAttribute('data-pr-key')).toBe('acme/web#3')
  })

  it('focuses the list when ignoring empties it', async () => {
    listOpenPRs.mockResolvedValue({ items: [pr('acme', 'app', 1), pr('acme', 'app', 2)] })
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()

    await wrapper.get('button[aria-label="Ignore acme/app#1 or its repository"]').trigger('click')
    await flushPromises()
    await body().findAll('[role="menuitem"]').find((i) => i.text() === 'Ignore acme/app')?.trigger('click')
    await flushPromises()

    expect(wrapper.findAll('[role="list"] > li')).toHaveLength(0)
    expect(document.activeElement).toBe(wrapper.get('main > div[tabindex="-1"]').element)
  })
})

describe('PRListPage row status', () => {
  it('lists the rows first, then adds checks, unresolved threads and proposed replies from one call', async () => {
    document.body.innerHTML = '<div id="title-strip-actions"></div>'
    listOpenPRs.mockResolvedValue({ items: [pr('acme', 'web', 1), pr('acme', 'web', 2)] })
    listProposals.mockResolvedValue([{ owner: 'Acme', repo: 'web', number: 1 }])
    let answer!: (r: object) => void
    statuses.mockReset().mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)))
    const wrapper = mount(PRListPage, { attachTo: document.body })
    await flushPromises()
    const rows = () => wrapper.findAll('[role="list"] > li')
    expect(rows()).toHaveLength(2)
    expect(statuses).toHaveBeenCalledOnce()
    expect(rows()[0].text()).toContain('1 proposed reply')

    answer({ prs: [{ owner: 'acme', repo: 'web', number: 1, unresolved_count: 3, checks: { state: 'failure', total: 4, failed: 2, failures: [] } }, null] })
    await flushPromises()
    expect(rows()[0].text()).toContain('3 unresolved threads')
    expect(rows()[0].text()).toContain('2 of 4 checks failed')
    expect(rows()[1].text()).not.toContain('checks')
  })
})

describe('PRListPage refresh shortcut', () => {
  it('fetches the list again, but not while a review covers the page', async () => {
    document.body.innerHTML = '<div id="title-strip-actions"></div>'
    listOpenPRs.mockReset().mockResolvedValue({ items: [pr('acme', 'web', 1)] })
    const shown = ref(true)
    mount({ render: () => h(KeepAlive, () => (shown.value ? h(PRListPage) : null)) }, { attachTo: document.body })
    await flushPromises()
    const press = async () => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'r', ctrlKey: true, cancelable: true }))
      await flushPromises()
    }

    await press()
    expect(listOpenPRs).toHaveBeenCalledTimes(2)

    shown.value = false
    await flushPromises()
    await press()
    expect(listOpenPRs).toHaveBeenCalledTimes(2)
  })
})
