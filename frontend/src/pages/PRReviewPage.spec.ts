import { describe, expect, it, vi } from 'vite-plus/test'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import PRReviewPage from './PRReviewPage.vue'
import DiffReviewView from '@/components/diff/DiffReviewView.vue'
import CommentDetailPanel from '@/components/comment/CommentDetailPanel.vue'
import RunPanel from '@/components/run/RunPanel.vue'
import { useReviewTabs } from '@/composables/useReviewTabs'
import { GetCommentThreads, GetPROverview, GetPRStack, LoadPR, MergePR, PRStatuses, ReloadReviewActivity, ResolveThread } from '@/api/pr'
import type * as model from '@/types/model'

const api = vi.hoisted(() => ({ GetPRLocalPath: vi.fn(async (): Promise<string> => '') }))
vi.mock('@/api/pr', () => ({
  MergePR: vi.fn(async () => {}),
  GetPRStack: vi.fn(async () => []),
  LoadPR: vi.fn(async () => ({ title: 'Example', state: 'open', head_sha: 'abc' })),
  GetCommentThreads: vi.fn(async () => []),
  PRStatuses: vi.fn(async () => ({ prs: [], heads: [] })),
  ReloadReviewActivity: vi.fn(async () => []),
  ResolveThread: vi.fn(async () => {}),
  GetPROverview: vi.fn(async () => ({ reviews: [] })),
}))
vi.mock('@/bindings/app/internal/app/desktop', () => api)
vi.mock('@/api/preferences', () => ({
  GetToggles: vi.fn(async () => ({})),
  GetKeybindings: vi.fn(async () => ({})),
}))
vi.mock('@/composables/useCommands', async () => {
  const { ref } = await import('vue')
  return { commands: ref([]), loadCommands: vi.fn(async () => {}) }
})
const events = vi.hoisted(() => new Map<string, Set<(data: object) => void>>())
vi.mock('@/lib/platform/events', () => ({
  onEvent: (name: string, fn: (data: object) => void) => {
    const fns = events.get(name) ?? new Set()
    events.set(name, fns.add(fn))
    return () => fns.delete(fn)
  },
}))
const proposals = vi.hoisted(() => ({ ListProposals: vi.fn(async (): Promise<object[]> => []), PostProposal: vi.fn(), DiscardProposal: vi.fn(async () => {}) }))
vi.mock('@/api/proposals', () => proposals)

describe('PRReviewPage visibility', () => {
  it('shows merge controls and enables Files shortcuts by default, but not while explicitly hidden', async () => {
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number: 1, title: 'Example' } },
      global: {
        stubs: { DiffReviewView: true, RunPanel: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true, teleport: true },
      },
    })
    try {
      await flushPromises()
      useReviewTabs().reviewTab.value = 'files'
      await flushPromises()
      const merge = () => wrapper.find('[aria-label="Merge or close pull request"]')
      const active = () => wrapper.getComponent(DiffReviewView).props('active')
      expect(merge().exists()).toBe(true)
      expect(active()).toBe(true)

      await wrapper.setProps({ shown: false })
      expect(merge().exists()).toBe(false)
      expect(active()).toBe(false)

      await wrapper.setProps({ shown: true })
      expect(merge().exists()).toBe(true)
      expect(active()).toBe(true)
    } finally {
      wrapper.unmount()
    }
  })
})

describe('PRReviewPage runs', () => {
  async function open(path: string) {
    api.GetPRLocalPath.mockResolvedValue(path)
    document.body.innerHTML = '<div id="title-strip-actions"></div><div id="title-strip-pr-actions"></div>'
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number: 1, title: 'Example' } },
      attachTo: document.body,
      global: { stubs: { DiffReviewView: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true } },
    })
    await flushPromises()
    useReviewTabs().reviewTab.value = 'conversation'
    await flushPromises()
    return wrapper
  }
  const body = () => new DOMWrapper(document.body)
  const runIn = () => body().find('[aria-label="Local checkout for commands"]')

  it('toggles run history from the title strip, with Run in in its bar', async () => {
    const wrapper = await open('/src/repo')
    try {
      const toggle = body().find('#title-strip-actions [aria-label="Run history"]')
      expect(toggle.exists()).toBe(true)
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(false)
      await toggle.trigger('click')
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(true)
      expect(runIn().text()).toContain('/src/repo')
    } finally {
      wrapper.unmount()
    }
  })

  it('opens run history and points at Run in when a run starts with no path set', async () => {
    const wrapper = await open('')
    try {
      wrapper.getComponent(CommentDetailPanel).vm.$emit('ran')
      await flushPromises()
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(true)
      expect(runIn().text()).toContain('not set')
      expect(document.activeElement).toBe(runIn().element)
    } finally {
      wrapper.unmount()
    }
  })

  it('opens run history without moving focus when the path is set', async () => {
    const wrapper = await open('/src/repo')
    try {
      wrapper.getComponent(CommentDetailPanel).vm.$emit('ran')
      await flushPromises()
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(true)
      expect(document.activeElement).not.toBe(runIn().element)
    } finally {
      wrapper.unmount()
    }
  })
})

describe('PRReviewPage merge', () => {
  it('stays on its own PR when another page opens while the merge is on its way', async () => {
    let merged!: () => void
    vi.mocked(MergePR).mockImplementationOnce(() => new Promise((resolve) => (merged = resolve)))
    document.body.innerHTML = '<div id="title-strip-actions"></div><div id="title-strip-pr-actions"></div>'
    const open = (number: number) => mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number, title: 'Example' } },
      attachTo: document.body,
      global: { stubs: { DiffReviewView: true, RunPanel: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true } },
    })
    const press = async (role: string, label: string) => {
      const el = [...document.body.querySelectorAll<HTMLElement>(role)].find((b) => b.textContent?.trim() === label)
      expect(el).toBeDefined()
      el?.click()
      await flushPromises()
    }
    const first = open(1)
    await flushPromises()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'M', ctrlKey: true, shiftKey: true }))
    await flushPromises()
    await press('[role="menuitem"]', 'Merge')
    await press('[role="dialog"] button', 'Merge')
    first.unmount()

    const second = open(2)
    await flushPromises()
    vi.mocked(LoadPR).mockClear()
    merged()
    await flushPromises()
    const pr = { owner: 'org', repo: 'repo', number: 1 }
    expect(vi.mocked(MergePR).mock.calls).toEqual([[pr, 'merge', 'abc', false]])
    expect(vi.mocked(LoadPR).mock.calls).toEqual([[pr]])
    second.unmount()
  })
})

describe('PRReviewPage merge head', () => {
  it('merges the head on screen when the merge was asked for, not one a refresh brought behind the dialog', async () => {
    document.body.innerHTML = '<div id="title-strip-actions"></div><div id="title-strip-pr-actions"></div>'
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number: 1, title: 'Example' } },
      attachTo: document.body,
      global: { stubs: { DiffReviewView: true, RunPanel: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true } },
    })
    await flushPromises()
    let refreshed!: (s: model.PullRequestSummary) => void
    vi.mocked(LoadPR).mockImplementationOnce(() => new Promise((resolve) => (refreshed = resolve)))
    await new DOMWrapper(document.body).get('#title-strip-pr-actions button').trigger('click')
    const press = async (selector: string) => {
      [...document.body.querySelectorAll<HTMLElement>(selector)].find((b) => b.textContent?.trim() === 'Merge')?.click()
      await flushPromises()
    }
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'M', ctrlKey: true, shiftKey: true }))
    await flushPromises()
    await press('[role="menuitem"]')
    refreshed({ title: 'Example', state: 'open', head_sha: 'unseen' } as model.PullRequestSummary)
    await flushPromises()
    vi.mocked(MergePR).mockClear()
    await press('[role="dialog"] button')
    expect(vi.mocked(MergePR).mock.calls).toEqual([[expect.anything(), 'merge', 'abc', false]])
    wrapper.unmount()
  })

  async function askToMergeStacked() {
    document.body.innerHTML = '<div id="title-strip-actions"></div><div id="title-strip-pr-actions"></div>'
    vi.mocked(LoadPR).mockResolvedValueOnce({ title: 'Example', state: 'open', head_sha: 'abc', head_branch: 'feat2', base_branch: 'feat1', stack_base: 'main', stack_number: 7, stack_position: 2, stack_size: 4 } as model.PullRequestSummary)
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number: 2, title: 'Example' } },
      attachTo: document.body,
      global: { stubs: { DiffReviewView: true, RunPanel: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true } },
    })
    await flushPromises()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'M', ctrlKey: true, shiftKey: true }))
    await flushPromises()
    ;[...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((b) => b.textContent?.trim() === 'Merge')?.click()
    await flushPromises()
    vi.mocked(MergePR).mockClear()
    return { wrapper, dialog: () => document.body.querySelector('[role="dialog"]'), button: (text: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent?.includes(text)) }
  }
  const stack = [
    { number: 9, title: 'Merged already', state: 'merged', is_draft: false, html_url: 'u9' },
    { number: 1, title: 'Below', state: 'open', is_draft: false, html_url: 'u1' },
    { number: 2, title: 'Example', state: 'open', is_draft: false, html_url: 'u2' },
    { number: 3, title: 'Above', state: 'open', is_draft: false, html_url: 'u3' },
  ]

  it('lists the stacked PRs a merge takes before it can be confirmed', async () => {
    let listed!: (prs: model.StackedPR[]) => void
    vi.mocked(GetPRStack).mockImplementationOnce(() => new Promise((resolve) => (listed = resolve)))
    const { wrapper, dialog, button } = await askToMergeStacked()
    expect(wrapper.emitted('update-pr-meta')?.at(-1)).toMatchObject([{ stack: { position: 2, size: 4, base: 'main' } }])
    expect(button('Merge')?.disabled).toBe(true)
    listed(stack)
    await flushPromises()
    expect(dialog()?.textContent).toContain('Merge 2 stacked pull requests?')
    expect([...document.body.querySelectorAll('[role="dialog"] li')].map((li) => li.textContent?.trim())).toEqual(['#1Below', '#2ExampleThis one'])
    button('Merge')?.click()
    await flushPromises()
    expect(vi.mocked(MergePR).mock.calls).toEqual([[expect.anything(), 'merge', 'abc', true]])
    wrapper.unmount()
  })

  it('opens a stacked PR clicked in the list instead of merging', async () => {
    vi.mocked(GetPRStack).mockResolvedValueOnce(stack)
    const { wrapper, dialog, button } = await askToMergeStacked()
    button('Below')?.click()
    await flushPromises()
    expect(wrapper.emitted('open-review')).toEqual([[{ owner: 'org', repo: 'repo', number: 1, title: 'Below', state: 'open', is_draft: false, html_url: 'u1' }]])
    expect(MergePR).not.toHaveBeenCalled()
    expect(dialog()).toBeNull()
    wrapper.unmount()
  })

  it('says the ones below merge too when the stack cannot be listed', async () => {
    vi.mocked(GetPRStack).mockRejectedValueOnce(new Error('github: down'))
    const { wrapper, dialog, button } = await askToMergeStacked()
    expect(dialog()?.textContent).toContain('also merges every open one below it into main')
    expect(dialog()?.textContent).toContain('github: down')
    expect(button('Merge')?.disabled).toBe(false)
    wrapper.unmount()
  })
})

describe('PRReviewPage following GitHub', () => {
  const pr = { owner: 'org', repo: 'repo', number: 1 }
  const status = (s: Partial<model.PRStatus> = {}) => ({ ...pr, title: 'Example', state: 'open', head_sha: 'abc', mergeable: 'mergeable', thread_count: 1, checks: { state: 'none', failures: [] }, ...s }) as model.PRStatus
  const comment = (id: number, body: string) => ({ id, body, in_reply_to_id: 0, review_id: 1, author_login: 'dev', author_avatar: '', diff_hunk: '', created_at: '', is_suggestion: false })
  const thread = (root_id: number, extra: Partial<model.CommentThreadDTO> = {}): model.CommentThreadDTO => ({
    root_id, review_id: 1, node_id: '', comments: [comment(root_id, `thread ${root_id}`)], resolved: false, path: 'a.ts', line: 1, side: 'RIGHT', outdated: false, ...extra,
  })
  const proposal = (id: string, thread_id: number) => ({ ...pr, id, thread_id, source: 'Claude Code', body: `answer ${id}`, resolve: true, status: 'open', created_at: 'a', updated_at: 'a' })
  const emit = (name: string, data: object) => events.get(name)?.forEach((fn) => fn(data))

  async function open(threads: model.CommentThreadDTO[]) {
    document.body.innerHTML = '<div id="title-strip-actions"></div><div id="title-strip-pr-actions"></div>'
    vi.mocked(PRStatuses).mockResolvedValue({ prs: [status()], heads: [] })
    vi.mocked(GetCommentThreads).mockResolvedValue(threads)
    vi.mocked(ReloadReviewActivity).mockReset().mockResolvedValue(threads)
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { ...pr, title: 'Example' }, tab: 'conversation' },
      attachTo: document.body,
      global: { stubs: { DiffReviewView: true, RunPanel: true, PROverviewPanel: true } },
    })
    await flushPromises()
    return wrapper
  }
  const refresh = () => new DOMWrapper(document.body).get('#title-strip-pr-actions button')

  it('opens on the view it is given', async () => {
    const wrapper = await open([thread(1)])
    expect(useReviewTabs().reviewTab.value).toBe('conversation')
    wrapper.unmount()
  })

  it('keeps the description on screen when a quiet update brings a newer one', async () => {
    const overview = (body: string, comments: object[]) => ({ summary: { ...pr, body }, reviews: [], general_comments: comments, review_numbers: {} }) as never
    vi.mocked(GetPROverview).mockResolvedValue(overview('as read', []))
    const wrapper = await open([thread(1)])
    const shown = () => wrapper.getComponent({ name: 'PROverviewPanel' }).props('overview') as model.PROverviewDTO
    vi.mocked(GetPROverview).mockResolvedValue(overview('rewritten', [{ id: 1 }]))
    emit('pr:updated', { ...pr, status: status({ comment_count: 1 }) })
    await flushPromises()
    expect(shown().general_comments).toHaveLength(1)
    expect(shown().summary.body).toBe('as read')
    wrapper.unmount()
  })

  it('brings in a new reply without touching the open thread or the reply being written', async () => {
    const wrapper = await open([thread(1), thread(2)])
    const box = wrapper.get('textarea')
    await box.setValue('half a reply')
    vi.mocked(ReloadReviewActivity).mockResolvedValue([thread(1, { comments: [comment(1, 'thread 1'), comment(10, 'a new reply')] }), thread(2), thread(3)])
    emit('pr:updated', { ...pr, status: status({ review_count: 1 }) })
    await flushPromises()
    expect(wrapper.text()).toContain('a new reply')
    expect(wrapper.findAll('[role="option"]')).toHaveLength(3)
    expect(wrapper.get('textarea').element).toBe(box.element)
    expect(box.element.value).toBe('half a reply')
    await box.setValue('')
    wrapper.unmount()
  })

  it('moves to the reply box and resolves the open thread from the keyboard, once per press', async () => {
    const wrapper = await open([thread(1), thread(2), thread(3)])
    const press = async (init: KeyboardEventInit) => {
      const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })
      ;(document.activeElement ?? document.body).dispatchEvent(event)
      await flushPromises()
      return event
    }
    // A phone shows only the thread list until a thread opens.
    const hiddenOnPhone = () => wrapper.get('textarea').element.closest('.max-md\\:hidden')
    expect(hiddenOnPhone()).not.toBeNull()
    // Cancelled, or the key would be typed into the box it focuses.
    expect((await press({ key: 'r' })).defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(wrapper.get('textarea').element)
    expect(hiddenOnPhone()).toBeNull()
    await press({ key: 'e' })
    expect(ResolveThread).not.toHaveBeenCalled()

    wrapper.get('textarea').element.blur()
    await press({ key: 'e' })
    await press({ key: 'e', repeat: true })
    expect(vi.mocked(ResolveThread).mock.calls).toEqual([[expect.objectContaining(pr), 1]])
    wrapper.unmount()
  })

  it('only offers a refresh for new commits, and loads them when pressed', async () => {
    const wrapper = await open([thread(1)])
    vi.mocked(LoadPR).mockClear()
    expect(refresh().attributes('aria-label')).toBe('Refresh pull request')
    emit('pr:updated', { ...pr, status: status({ head_sha: 'def' }) })
    await flushPromises()
    expect(refresh().text().replace(/\s+/g, ' ')).toBe('New commits.Refresh')
    expect(LoadPR).not.toHaveBeenCalled()

    vi.mocked(LoadPR).mockResolvedValueOnce({ title: 'Example', state: 'open', head_sha: 'def' } as model.PullRequestSummary)
    vi.mocked(PRStatuses).mockResolvedValue({ prs: [status({ head_sha: 'def' })], heads: [] })
    await refresh().trigger('click')
    await flushPromises()
    expect(LoadPR).toHaveBeenCalledOnce()
    expect(refresh().attributes('aria-label')).toBe('Refresh pull request')
    wrapper.unmount()
  })

  it('drops the Merge button and reports the state and checks when the PR is merged elsewhere', async () => {
    const wrapper = await open([])
    const merge = () => document.body.querySelector('[aria-label="Merge or close pull request"]')
    expect(merge()).not.toBeNull()
    const checks = { state: 'success', total: 1, passed: 1, failed: 0, pending: 0, skipped: 0, failures: [] }
    emit('pr:updated', { ...pr, status: status({ state: 'merged', checks }) })
    await flushPromises()
    expect(merge()).toBeNull()
    expect(wrapper.emitted('update-pr-meta')?.at(-1)).toEqual([expect.objectContaining({ ...pr, state: 'merged', checks })])
    wrapper.unmount()
  })

  it('lists a resolved thread with a proposed reply, and offers Discard for one whose thread is gone', async () => {
    proposals.ListProposals.mockResolvedValue([proposal('a', 2), proposal('b', 77)])
    const wrapper = await open([thread(1), thread(2, { resolved: true }), thread(3, { resolved: true })])
    expect(wrapper.findAll('[role="option"]').map((o) => o.attributes('data-root-id'))).toEqual(['1', '2'])
    expect(wrapper.findAll('[role="option"]')[1].text()).toContain('Proposed reply')
    expect(useReviewTabs().proposalCount.value).toBe(2)
    // Read again first: the thread may be newer than those loaded.
    expect(ReloadReviewActivity).toHaveBeenCalledOnce()
    expect(wrapper.text()).toContain('Replies without a thread')
    const stray = wrapper.get('aside [aria-label^="Reply proposed"]')
    expect(stray.text()).toContain('answer b')
    await stray.get('button').trigger('click')
    await flushPromises()
    expect(proposals.DiscardProposal).toHaveBeenCalledWith('b')
    expect(wrapper.text()).not.toContain('Replies without a thread')
    wrapper.unmount()
  })

  it('shows a posted reply in its thread at once, before GitHub lists it', async () => {
    proposals.ListProposals.mockResolvedValue([proposal('a', 1)])
    const wrapper = await open([thread(1), thread(2)])
    useReviewTabs().reviewTab.value = 'conversation'
    proposals.PostProposal.mockResolvedValueOnce({
      proposal: { ...proposal('a', 1), body: 'as I wrote it', status: 'posted', url: 'https://github.com/org/repo/pull/1#discussion_r99' },
      warning: 'The conversation could not be resolved.',
    })
    const card = wrapper.get('[aria-label^="Reply proposed"]')
    await card.findAll('button').find((b) => b.text() === 'Post reply')?.trigger('click')
    await flushPromises()
    expect(proposals.PostProposal).toHaveBeenCalledWith('a', 'answer a', true)
    expect(wrapper.text()).toContain('as I wrote it')
    expect(ReloadReviewActivity).toHaveBeenCalled()
    expect(useReviewTabs().proposalCount.value).toBe(0)
    // Resolving failed, so the thread stays open.
    expect(wrapper.findAll('[role="option"]')).toHaveLength(2)
    wrapper.unmount()
    proposals.ListProposals.mockResolvedValue([])
  })

  it('moves an edited reply that was withdrawn meanwhile to the reply box of its thread', async () => {
    proposals.ListProposals.mockResolvedValue([proposal('w', 1)])
    const wrapper = await open([thread(1)])
    const card = wrapper.get('[aria-label^="Reply proposed"]')
    await card.findAll('button').find((b) => b.text() === 'Edit')?.trigger('click')
    await card.get('textarea').setValue('my own words')
    proposals.ListProposals.mockResolvedValue([])
    emit('proposal:updated', pr)
    await flushPromises()
    const box = wrapper.get('textarea[placeholder^="Write a reply"]')
    expect((box.element as HTMLTextAreaElement).value).toBe('my own words')
    await box.setValue('')
    wrapper.unmount()
  })

  it('keeps a reply on a new thread to itself when the threads could not be read, and looks again', async () => {
    const wrapper = await open([thread(1)])
    vi.mocked(ReloadReviewActivity).mockRejectedValueOnce(new Error('github: 502'))
    proposals.ListProposals.mockResolvedValue([proposal('n', 9)])
    emit('proposal:updated', pr)
    await flushPromises()
    expect(wrapper.text()).not.toContain('Replies without a thread')
    emit('proposal:updated', pr)
    await flushPromises()
    expect(ReloadReviewActivity).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Replies without a thread')
    wrapper.unmount()
    proposals.ListProposals.mockResolvedValue([])
  })

  it('rescues an edited reply that was withdrawn while the page was closed', async () => {
    proposals.ListProposals.mockResolvedValue([proposal('c', 1)])
    const first = await open([thread(1)])
    const card = first.get('[aria-label^="Reply proposed"]')
    await card.findAll('button').find((b) => b.text() === 'Edit')?.trigger('click')
    await card.get('textarea').setValue('written before leaving')
    first.unmount()
    proposals.ListProposals.mockResolvedValue([])
    const again = await open([thread(1)])
    const box = again.get('textarea[placeholder^="Write a reply"]')
    expect((box.element as HTMLTextAreaElement).value).toBe('written before leaving')
    await box.setValue('')
    again.unmount()
  })
})
