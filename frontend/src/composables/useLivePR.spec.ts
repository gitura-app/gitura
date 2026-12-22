import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { effectScope, ref, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type * as model from '@/types/model'
import { useLivePR } from './useLivePR'

const PRStatuses = vi.hoisted(() => vi.fn())
vi.mock('@/api/pr', () => ({ PRStatuses }))
const events = vi.hoisted(() => new Set<(update: object) => void>())
vi.mock('@/lib/platform/events', () => ({
  onEvent: (_name: string, fn: (update: object) => void) => {
    events.add(fn)
    return () => events.delete(fn)
  },
}))
const page = vi.hoisted(() => ({ visibility: null as null | { value: string } }))
vi.mock('@vueuse/core', async (importOriginal) => {
  const { ref } = await import('vue')
  page.visibility = ref('visible')
  return { ...(await importOriginal<object>()), useDocumentVisibility: () => page.visibility }
})

const pr = { owner: 'o', repo: 'r', number: 1 }
const base = { ...pr, title: 'T', state: 'open', is_draft: false, head_sha: 'a', base_branch: 'main', has_conflicts: false, mergeable: 'mergeable', thread_count: 1, unresolved_count: 1, comment_count: 0, review_count: 1 }
const status = (s: object = {}) => ({ ...base, ...s }) as model.PRStatus
const summary = (s: Partial<model.PullRequestSummary> = {}): model.PullRequestSummary => ({
  ...base, id: 1, body: '', head_branch: 'f', head_owner: 'o', head_repo: 'r', node_id: '', html_url: '', author_login: '', labels: [], ...s,
})
const emit = (s: object) => events.forEach((fn) => fn({ ...pr, ...s, status: status(s) }))

const scopes: { stop: () => void }[] = []
function live(reload = vi.fn(async () => true)) {
  const shown = ref(true)
  const loaded = shallowRef<model.PullRequestSummary | null>(summary())
  const scope = effectScope()
  scopes.push(scope)
  const it = scope.run(() => useLivePR(pr, () => shown.value, loaded, reload))
  if (!it) throw new Error('no scope')
  return { ...it, shown, loaded, reload }
}

beforeEach(() => PRStatuses.mockReset().mockImplementation(async () => ({ prs: [status()], heads: [] })))
afterEach(() => {
  scopes.splice(0).forEach((s) => s.stop())
  if (page.visibility) page.visibility.value = 'visible'
  vi.useRealTimers()
})

describe('useLivePR watching', () => {
  it('asks to watch while shown in a visible tab, and again every five minutes', async () => {
    vi.useFakeTimers()
    const { shown } = live()
    expect(PRStatuses.mock.calls).toEqual([[[pr], true]])
    await vi.advanceTimersByTimeAsync(5 * 60_000)
    expect(PRStatuses).toHaveBeenCalledTimes(2)

    shown.value = false
    await vi.advanceTimersByTimeAsync(20 * 60_000)
    expect(PRStatuses).toHaveBeenCalledTimes(2)
    shown.value = true
    await vi.advanceTimersByTimeAsync(0)
    expect(PRStatuses).toHaveBeenCalledTimes(3)

    if (page.visibility) page.visibility.value = 'hidden'
    await vi.advanceTimersByTimeAsync(20 * 60_000)
    expect(PRStatuses).toHaveBeenCalledTimes(3)
  })

  it('reads the conversation again after an edit, which changes no count', async () => {
    PRStatuses.mockResolvedValue({ prs: [status({ updated_at: '1' })], heads: [] })
    const { reload } = live()
    await flushPromises()
    expect(reload).not.toHaveBeenCalled()
    emit({ updated_at: '2' })
    await flushPromises()
    expect(reload).toHaveBeenCalledOnce()
  })

  it('drops an answer an event overtook, and stops listening with its page', async () => {
    let answer!: (r: object) => void
    PRStatuses.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)))
    const { state } = live()
    emit({ state: 'merged' })
    answer({ prs: [status()] })
    await flushPromises()
    expect(state.value).toBe('merged')
    scopes.splice(0).forEach((s) => s.stop())
    expect(events.size).toBe(0)
  })
})

describe('useLivePR changes', () => {
  it('reloads the conversation when only that moved, and ignores another PR', async () => {
    const { reload, outdated } = live()
    await flushPromises()
    expect(reload).not.toHaveBeenCalled()
    events.forEach((fn) => fn({ ...pr, number: 2, status: status({ number: 2, comment_count: 9 }) }))
    await flushPromises()
    expect(reload).not.toHaveBeenCalled()

    emit({ comment_count: 1 })
    await flushPromises()
    expect(reload).toHaveBeenCalledOnce()
    expect(outdated.value).toBe('')
  })

  it('tries a failed reload again at the next change', async () => {
    const reload = vi.fn(async () => true).mockResolvedValueOnce(false)
    live(reload)
    await flushPromises()
    emit({ comment_count: 1 })
    await flushPromises()
    emit({ comment_count: 1, checks: {} })
    await flushPromises()
    expect(reload).toHaveBeenCalledTimes(2)
  })

  it('only offers a refresh for new commits, leaving threads placed on the new head for it', async () => {
    const { reload, outdated, loadWith, loaded } = live()
    await flushPromises()
    emit({ head_sha: 'b', thread_count: 2 })
    await flushPromises()
    expect(outdated.value).toBe('commits')
    expect(reload).not.toHaveBeenCalled()

    PRStatuses.mockResolvedValue({ prs: [status({ head_sha: 'b', thread_count: 2 })] })
    await loadWith(async () => {
      expect(outdated.value).toBe('')
      loaded.value = summary({ head_sha: 'b' })
      return true
    })
    await flushPromises()
    expect(outdated.value).toBe('')
    expect(reload).not.toHaveBeenCalled()
  })

  it('still brings in a change that a failed refresh was to bring', async () => {
    const reload = vi.fn(async () => true).mockResolvedValueOnce(false)
    const { loadWith } = live(reload)
    await flushPromises()
    emit({ comment_count: 1 })
    await flushPromises()
    PRStatuses.mockResolvedValue({ prs: [status({ comment_count: 1 })] })
    expect(await loadWith(async () => false)).toBe(false)
    await flushPromises()
    expect(reload).toHaveBeenCalledTimes(2)
  })

  it.each([[{ title: 'X' }], [{ base_branch: 'dev' }], [{ is_draft: true }], [{ state: 'closed' }]])('offers a refresh when %o changed', async (change) => {
    const { outdated } = live()
    await flushPromises()
    emit(change)
    expect(outdated.value).toBe('details')
  })

  it('shows a merge elsewhere at once, and keeps the known conflicts while GitHub works them out', async () => {
    const { state, conflicted, loaded } = live()
    await flushPromises()
    loaded.value = summary({ has_conflicts: true })
    emit({ state: 'merged', mergeable: 'unknown' })
    expect(state.value).toBe('merged')
    expect(conflicted.value).toBe(true)
    emit({ mergeable: 'mergeable' })
    expect(conflicted.value).toBe(false)
  })
})
