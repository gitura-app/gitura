import { ref, computed, watch } from 'vue'
import { onEvent } from '@/lib/platform/events'
import { GetCommentThreads, GetPROverview, LoadPR, ReloadReviewActivity, ResolveThread, UnresolveThread } from '@/api/pr'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'
import { samePR } from '@/lib/pr/prKey'
import { toast } from 'vue-sonner'
import { errorMessage } from '@/lib/utils'

type LoadProgress = Pick<model.LoadProgress, 'loaded' | 'total'>

const superseded = (err: unknown) => errorMessage(err).includes('superseded')

/** Loads pr for a page with nothing on screen yet. */
async function firstLoad(pr: PRId): Promise<model.PullRequestSummary> {
  try {
    return await LoadPR(pr)
  } catch (err) {
    if (!superseded(err)) throw err
    // Another tab is loading this PR too and its load won. Reading what that one loads, not loading again, keeps two
    // tabs from superseding each other in turn.
    return (await GetPROverview(pr, false)).summary
  }
}

/**
 * useCommentThreads provides reactive state and actions for a PR's comment threads.
 * Call loadPR() on mount to fetch PR metadata and comment threads. `keep` names resolved threads the Unresolved filter
 * lists all the same.
 */
export function useCommentThreads(pr: PRId, keep: (rootId: number) => boolean = () => false) {
  const threads = ref<model.CommentThreadDTO[]>([])
  const prSummary = ref<model.PullRequestSummary | null>(null)
  const loading = ref(false)
  const error = ref('')
  const showResolved = ref(false)
  const loadProgress = ref<LoadProgress>({ loaded: 0, total: -1 })
  const currentIndex = ref(0)

  /** A resolved thread that stays listed while it is open: only the user's own resolve takes a thread from under them. */
  const pinned = ref<number | null>(null)
  const isOpen = (t: model.CommentThreadDTO) => !t.resolved || keep(t.root_id) || t.root_id === pinned.value

  /** Threads the Unresolved filter lists. */
  const openThreads = computed(() => threads.value.filter(isOpen))
  /** Active navigation queue. */
  const queue = computed(() => (showResolved.value ? threads.value : openThreads.value))

  const currentThread = computed<model.CommentThreadDTO | null>(
    () => queue.value[currentIndex.value] ?? null
  )
  const isAtEnd = computed(() => currentIndex.value >= queue.value.length - 1)
  const canGoForward = computed(() => !isAtEnd.value && queue.value.length > 0)
  const canGoBack = computed(() => currentIndex.value > 0)

  function goNext(): void {
    if (canGoForward.value) currentIndex.value++
  }
  function goPrev(): void {
    if (canGoBack.value) currentIndex.value--
  }

  watch(currentThread, (thread) => {
    pinned.value = thread?.resolved && !showResolved.value ? thread.root_id : null
  })

  // The open thread stays open wherever a changed queue lists it; one that left gives its place to the next. Sync, while
  // the index is still one into the old queue.
  watch(queue, (list, before) => {
    const index = list.findIndex((t) => t.root_id === before[currentIndex.value]?.root_id)
    currentIndex.value = index >= 0 ? index : Math.max(0, Math.min(currentIndex.value, list.length - 1))
  }, { flush: 'sync' })

  /** Resolves to false when the load failed; a failed refresh keeps what is on screen and reports in a toast. */
  async function loadPR(): Promise<boolean> {
    loading.value = true
    loadProgress.value = { loaded: 0, total: -1 }
    // A refresh keeps the filter and the open thread.
    const refreshing = !!prSummary.value
    if (!refreshing) {
      showResolved.value = false
      currentIndex.value = 0
    }

    const unsubscribeProgress = onEvent<LoadProgress & PRId>('pr:load-progress', (progress) => {
      if (samePR(progress, pr)) loadProgress.value = progress
    })

    try {
      const summary = await (refreshing ? LoadPR(pr) : firstLoad(pr))
      threads.value = withSettling(await GetCommentThreads(pr, true))
      // Set last: the page shows its content once there is a summary, and the threads must already be there.
      prSummary.value = summary
      error.value = ''
      return true
    } catch (err) {
      // A newer load of this PR won, and reports its own outcome.
      if (refreshing && superseded(err)) return false
      if (refreshing) toast.error('Could not refresh pull request: ' + errorMessage(err))
      else error.value = errorMessage(err)
      return false
    } finally {
      loading.value = false
      unsubscribeProgress()
    }
  }

  function toggleShowResolved(): void {
    showResolved.value = !showResolved.value
  }

  /** Resolve and unresolve calls on their way, by thread: what GitHub answers meanwhile doesn't have them yet. */
  const settling = new Map<number, boolean>()
  const withSettling = (list: model.CommentThreadDTO[]) => list.map((t) => ({ ...t, resolved: settling.get(t.root_id) ?? t.resolved }))
  /** Comments added here that GitHub may take a moment to list, by ID, with when to stop waiting for each. */
  const added = new Map<number, number>()
  const ADDED_WAIT_MS = 15_000

  function mergeComments(old: model.ReviewCommentDTO[], next: model.ReviewCommentDTO[]): model.ReviewCommentDTO[] {
    const known = new Map(old.map((c) => [c.id, c]))
    const listed = new Set(next.map((c) => c.id))
    listed.forEach((id) => added.delete(id))
    const waiting = old.filter((c) => !listed.has(c.id) && (added.get(c.id) ?? 0) > Date.now())
    return [...next.map((c) => Object.assign(known.get(c.id) ?? c, c)), ...waiting]
  }

  /**
   * Brings fresh into the threads on screen. Known threads and comments keep their objects, which open replies, edits and
   * the code shown for a thread hang on, and the open thread stays open.
   */
  function showThreads(fresh: model.CommentThreadDTO[]): void {
    const open = currentThread.value?.root_id
    const known = new Map(threads.value.map((t) => [t.root_id, t]))
    if (!showResolved.value && open && fresh.some((t) => t.root_id === open && t.resolved)) pinned.value = open
    threads.value = fresh.map((next) => {
      const old = known.get(next.root_id)
      if (!old) return next
      return Object.assign(old, next, { resolved: settling.get(next.root_id) ?? next.resolved, comments: mergeComments(old.comments, next.comments) })
    })
  }

  let latestReload = 0
  /** Fetches threads and reviews from GitHub again, so new ones show up; false when that failed, said in a toast unless quiet. */
  async function reloadReviewActivity(quiet = false): Promise<boolean> {
    const at = ++latestReload
    // The user asked, maybe because they just deleted one of these.
    if (!quiet) added.clear()
    try {
      const fresh = await ReloadReviewActivity(pr)
      if (at === latestReload) showThreads(fresh)
      return true
    } catch (err) {
      if (!quiet) toast.error('Could not refresh comments: ' + errorMessage(err))
      return false
    }
  }

  /** Shows thread rootId resolved or not, by the user's own hand: a pin only keeps what others resolved. */
  function showResolvedState(rootId: number, resolved: boolean): void {
    const thread = threads.value.find((t) => t.root_id === rootId)
    if (thread) thread.resolved = resolved
    // After the thread, or one just unresolved would leave the list for a moment and lose its place.
    if (pinned.value === rootId) pinned.value = null
  }

  /** Sets thread rootId's resolved state through call, at once on screen and back again when it fails. */
  async function setResolved(rootId: number, resolved: boolean, call: () => Promise<void>, failure: string): Promise<void> {
    if (!threads.value.some((t) => t.root_id === rootId)) return
    showResolvedState(rootId, resolved)
    settling.set(rootId, resolved)
    try {
      await call()
    } catch (err) {
      // Looked up again: a refresh meanwhile replaces the thread.
      showResolvedState(rootId, !resolved)
      toast.error(`${failure}: ${errorMessage(err)}`)
    } finally {
      settling.delete(rootId)
    }
  }

  function resolveThread(rootId: number): Promise<void> {
    return setResolved(rootId, true, () => ResolveThread(pr, rootId), 'Could not resolve conversation')
  }

  function unresolveThread(rootId: number): Promise<void> {
    return setResolved(rootId, false, () => UnresolveThread(pr, rootId), 'Could not unresolve conversation')
  }

  /** Shows thread rootId resolved, for one the backend has resolved already. */
  function markResolved(rootId: number): void {
    showResolvedState(rootId, true)
  }

  /**
   * addReplyToThread inserts a newly-created reply into the matching thread
   * so the UI updates immediately without reloading.
   */
  async function addReplyToThread(comment: model.ReviewCommentDTO): Promise<void> {
    const thread = threads.value.find((t) => t.root_id === comment.in_reply_to_id)
    if (thread) {
      added.set(comment.id, Date.now() + ADDED_WAIT_MS)
      if (!thread.comments.some((c) => c.id === comment.id)) thread.comments.push(comment)
      return
    }

    // Fallback: if the thread is not currently present in local state,
    // refresh from backend cache to avoid dropping the reply in UI.
    try {
      threads.value = withSettling(await GetCommentThreads(pr, true))
    } catch (err) {
      toast.error('Could not refresh comments: ' + errorMessage(err))
    }
  }

  return {
    threads,
    prSummary,
    loading,
    error,
    showResolved,
    loadProgress,
    currentIndex,
    queue,
    openThreads,
    currentThread,
    isAtEnd,
    canGoForward,
    canGoBack,
    loadPR,
    toggleShowResolved,
    reloadReviewActivity,
    goNext,
    goPrev,
    resolveThread,
    unresolveThread,
    markResolved,
    addReplyToThread,
  }
}
