import { describe, it, expect, vi } from 'vite-plus/test'
import { nextTick } from 'vue'

const GetCommentThreads = vi.fn()
const LoadPR = vi.fn().mockResolvedValue({ number: 1 })
const GetPROverview = vi.fn()
const ReloadReviewActivity = vi.fn()
const ResolveThread = vi.fn()
const UnresolveThread = vi.fn()
vi.mock('@/api/pr', () => ({
  ReloadReviewActivity: (...a: unknown[]) => ReloadReviewActivity(...a),
  ResolveThread: (...a: unknown[]) => ResolveThread(...a),
  UnresolveThread: (...a: unknown[]) => UnresolveThread(...a),
  GetPROverview: (...a: unknown[]) => GetPROverview(...a),
  LoadPR: (...a: unknown[]) => LoadPR(...a),
  GetCommentThreads: (...a: unknown[]) => GetCommentThreads(...a),
}))
const listeners = new Set<(progress: object) => void>()
vi.mock('@/lib/platform/events', () => ({
  onEvent: (_name: string, fn: (progress: object) => void) => {
    listeners.add(fn)
    return () => listeners.delete(fn)
  },
}))

const { useCommentThreads } = await import('./useCommentThreads')

const toastError = vi.hoisted(() => vi.fn())
vi.mock('vue-sonner', () => ({ toast: { error: toastError } }))

const superseded = new Error('conflict: a later load of a pull request or checkout superseded this one')
const pr = { owner: 'o', repo: 'r', number: 1 }
const thread = (root_id: number, resolved = false) => ({ root_id, resolved })

describe('useCommentThreads refresh', () => {
  it('keeps the filter and the open thread when the PR is loaded again', async () => {
    GetCommentThreads.mockResolvedValue([thread(1), thread(2, true), thread(3), thread(4)])
    const review = useCommentThreads(pr)
    await review.loadPR()
    review.toggleShowResolved()
    review.goNext(); review.goNext()
    expect(review.currentThread.value?.root_id).toBe(3)

    GetCommentThreads.mockResolvedValue([thread(0), thread(1), thread(2, true), thread(3), thread(4)])
    await review.loadPR()
    await nextTick()

    expect(review.showResolved.value).toBe(true)
    expect(review.currentThread.value?.root_id).toBe(3)
  })

  it('keeps what is loaded when a refresh fails, and shows the error only when nothing is loaded yet', async () => {
    GetCommentThreads.mockResolvedValue([thread(1), thread(2)])
    const review = useCommentThreads(pr)
    LoadPR.mockRejectedValueOnce('github: 502')
    expect(await review.loadPR()).toBe(false)
    expect(review.error.value).toBe('github: 502')

    expect(await review.loadPR()).toBe(true)
    expect(review.error.value).toBe('')

    LoadPR.mockRejectedValueOnce('github: 502')
    expect(await review.loadPR()).toBe(false)
    expect(review.error.value).toBe('')
    expect(review.threads.value).toHaveLength(2)
  })

  it('stays quiet when a newer load of the PR superseded a refresh', async () => {
    GetCommentThreads.mockResolvedValue([thread(1)])
    const review = useCommentThreads(pr)
    await review.loadPR()
    LoadPR.mockRejectedValueOnce(superseded)
    expect(await review.loadPR()).toBe(false)
    expect(review.error.value).toBe('')
    expect(toastError).not.toHaveBeenCalledWith(expect.stringContaining('superseded'))
    expect(GetPROverview).not.toHaveBeenCalled()
  })

  it('shows what the other tab loaded when its load superseded the first one here', async () => {
    GetCommentThreads.mockResolvedValue([thread(1)])
    GetPROverview.mockResolvedValueOnce({ summary: { number: 1, title: 'Loaded there' } })
    const review = useCommentThreads(pr)
    LoadPR.mockRejectedValueOnce(superseded)
    expect(await review.loadPR()).toBe(true)
    expect(GetPROverview).toHaveBeenCalledWith(pr, false)
    expect(review.prSummary.value?.title).toBe('Loaded there')
    expect(review.threads.value).toHaveLength(1)
  })

  it('shows an error to retry from when the PR the other tab loads cannot be read either', async () => {
    const review = useCommentThreads(pr)
    LoadPR.mockRejectedValueOnce(superseded)
    GetPROverview.mockRejectedValueOnce(superseded)
    expect(await review.loadPR()).toBe(false)
    expect(review.error.value).toContain('superseded')
  })
})

describe('useCommentThreads targets', () => {
  const other = { owner: 'o', repo: 'r', number: 2 }

  it('follows the progress of its own PR only, whatever casing the event spells it with', async () => {
    const finish: (() => void)[] = []
    LoadPR.mockImplementation(() => new Promise((resolve) => finish.push(() => resolve({ number: 1 }))))
    GetCommentThreads.mockResolvedValue([])
    const reviews = [useCommentThreads(pr), useCommentThreads(other)]
    const loads = reviews.map((r) => r.loadPR())
    const progress = (p: object) => listeners.forEach((fn) => fn(p))
    progress({ ...pr, owner: 'O', loaded: 3, total: 9 })
    progress({ ...other, loaded: 5, total: 6 })
    progress({ ...pr, repo: 'fork', loaded: 8, total: 8 })
    expect(reviews.map((r) => r.loadProgress.value.loaded)).toEqual([3, 5])

    finish.forEach((f) => f())
    await Promise.all(loads)
    expect(listeners.size).toBe(0)
    LoadPR.mockReset().mockResolvedValue({ number: 1 })
  })

  it('reads the threads of the PR it loaded when another one is opened while the load runs', async () => {
    let finish!: (summary: object) => void
    LoadPR.mockImplementationOnce(() => new Promise((resolve) => (finish = resolve)))
    GetCommentThreads.mockReset().mockResolvedValue([])
    const first = useCommentThreads(pr).loadPR()
    await useCommentThreads(other).loadPR()
    finish({ number: 1 })
    await first
    expect(GetCommentThreads.mock.calls).toEqual([[other, true], [pr, true]])
  })
})

describe('useCommentThreads filter', () => {
  it('keeps the open thread open when the other filter lists it too', async () => {
    GetCommentThreads.mockResolvedValue([thread(1, true), thread(2), thread(3, true), thread(4)])
    const review = useCommentThreads(pr)
    await review.loadPR()
    review.goNext()
    expect(review.currentThread.value?.root_id).toBe(4)

    review.toggleShowResolved()
    expect(review.currentThread.value?.root_id).toBe(4)
    review.goPrev()
    expect(review.currentThread.value?.root_id).toBe(3)

    review.toggleShowResolved()
    await nextTick()
    expect(review.currentThread.value?.root_id).toBe(4)
  })
})

describe('useCommentThreads quiet reload', () => {
  const comment = (id: number, body = 'x') => ({ id, body, in_reply_to_id: 0 })
  const full = (root_id: number, extra: object = {}) => ({ root_id, resolved: false, comments: [comment(root_id)], ...extra })

  async function open(keep?: (id: number) => boolean) {
    GetCommentThreads.mockResolvedValue([full(1), full(2), full(3)])
    const review = useCommentThreads(pr, keep)
    await review.loadPR()
    review.goNext()
    return review
  }

  it('brings in what is new under the open thread, keeping its objects', async () => {
    const review = await open()
    const [thread, root] = [review.currentThread.value, review.currentThread.value?.comments[0]]
    ReloadReviewActivity.mockResolvedValueOnce([full(9), full(1), full(2, { comments: [comment(2, 'edited'), comment(20)] }), full(3)])
    expect(await review.reloadReviewActivity(true)).toBe(true)
    expect(review.currentThread.value).toBe(thread)
    expect(review.currentIndex.value).toBe(2)
    expect(review.currentThread.value?.comments[0]).toBe(root)
    expect(review.currentThread.value?.comments.map((c) => c.body)).toEqual(['edited', 'x'])
  })

  it('keeps the open thread listed when it is resolved elsewhere, until the user moves on', async () => {
    const review = await open()
    ReloadReviewActivity.mockResolvedValueOnce([full(1), full(2, { resolved: true }), full(3)])
    await review.reloadReviewActivity(true)
    expect(review.currentThread.value?.root_id).toBe(2)
    review.goNext()
    await nextTick()
    expect(review.currentThread.value?.root_id).toBe(3)
    expect(review.queue.value.map((t) => t.root_id)).toEqual([1, 3])
  })

  it('goes to the next thread when the user resolves the open one', async () => {
    const review = await open()
    ResolveThread.mockResolvedValueOnce(undefined)
    await review.resolveThread(2)
    await nextTick()
    expect(review.currentThread.value?.root_id).toBe(3)
  })

  it('lists a resolved thread that is kept, as one with a proposed reply is', async () => {
    const review = await open((id) => id === 3)
    ReloadReviewActivity.mockResolvedValueOnce([full(1, { resolved: true }), full(2), full(3, { resolved: true })])
    await review.reloadReviewActivity(true)
    expect(review.queue.value.map((t) => t.root_id)).toEqual([2, 3])
  })

  it('keeps a reply just posted and a resolve on its way that GitHub does not answer with yet', async () => {
    const review = await open()
    await review.addReplyToThread({ ...comment(50), in_reply_to_id: 2 } as never)
    let resolved!: () => void
    ResolveThread.mockImplementationOnce(() => new Promise<void>((r) => (resolved = r)))
    const resolving = review.resolveThread(1)
    ReloadReviewActivity.mockResolvedValue([full(1), full(2), full(3)])
    await review.reloadReviewActivity(true)
    const byId = (id: number) => review.threads.value.find((t) => t.root_id === id)
    expect(byId(1)?.resolved).toBe(true)
    expect(byId(2)?.comments.map((c) => c.id)).toEqual([2, 50])
    resolved()
    await resolving
    // Asked for by the user, as after deleting that reply: GitHub's answer counts as it is.
    await review.reloadReviewActivity()
    expect(byId(2)?.comments.map((c) => c.id)).toEqual([2])
  })

  it('says a failed reload only when the user asked for it', async () => {
    const review = await open()
    toastError.mockClear()
    ReloadReviewActivity.mockReset().mockRejectedValue(new Error('github: 502'))
    expect(await review.reloadReviewActivity(true)).toBe(false)
    expect(toastError).not.toHaveBeenCalled()
    expect(await review.reloadReviewActivity()).toBe(false)
    expect(toastError).toHaveBeenCalledOnce()
  })

  it('lets go of a thread resolved elsewhere once the user changes it', async () => {
    const review = await open()
    ReloadReviewActivity.mockResolvedValueOnce([full(1), full(2, { resolved: true }), full(3)])
    await review.reloadReviewActivity(true)
    await nextTick()
    UnresolveThread.mockResolvedValueOnce(undefined)
    await review.unresolveThread(2)
    expect(review.currentThread.value?.root_id).toBe(2)
    ResolveThread.mockResolvedValueOnce(undefined)
    await review.resolveThread(2)
    expect(review.queue.value.map((t) => t.root_id)).toEqual([1, 3])
    expect(review.currentThread.value?.root_id).toBe(3)
  })

  it('keeps a resolve on its way through a refresh, and takes it back on the new thread when it fails', async () => {
    const review = await open()
    let fail!: (err: Error) => void
    ResolveThread.mockImplementationOnce(() => new Promise((_, reject) => (fail = reject)))
    const resolving = review.resolveThread(1)
    GetCommentThreads.mockResolvedValue([full(1), full(2), full(3)])
    await review.loadPR()
    const first = () => review.threads.value.find((t) => t.root_id === 1)?.resolved
    expect(first()).toBe(true)
    fail(new Error('github: 502'))
    await resolving
    expect(first()).toBe(false)
  })
})
