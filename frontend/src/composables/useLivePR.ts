import { computed, ref, watch, type Ref } from 'vue'
import { usePRStatus } from '@/composables/usePRStatus'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

// With updated_at, as an edited comment changes no count.
const conversationOf = (s: model.PRStatus) => [s.updated_at, s.thread_count, s.unresolved_count, s.comment_count, s.review_count].join()

/**
 * Compares the PR on screen (`summary`) with GitHub while `shown()`. New threads, reviews and comments are brought in through
 * `reloadConversation`, which resolves to false when it failed; anything that would change the diff or the description
 * under the reader only sets `outdated`.
 */
export function useLivePR(pr: PRId, shown: () => boolean, summary: Ref<model.PullRequestSummary | null>, reloadConversation: () => Promise<boolean>) {
  const { status, ask } = usePRStatus(pr, shown)

  // A status read before the last load began may be older than what that load brought.
  const current = ref(false)
  const now = computed(() => (current.value ? status.value : null))

  let seen = ''
  let due = false
  async function catchUp(): Promise<void> {
    const at = now.value
    // Threads are placed on the head they were read at, so with new commits they wait for the refresh.
    if (!due || !at || at.head_sha !== summary.value?.head_sha) return
    due = false
    if (!(await reloadConversation())) due = true
  }
  watch(status, (next) => {
    if (!next) return
    current.value = true
    const conversation = conversationOf(next)
    if (seen && conversation !== seen) due = true
    seen = conversation
    void catchUp()
  })
  watch(summary, () => void catchUp())

  /** Loads the PR through load, which resolves to false when it failed, then compares it with GitHub again. */
  async function loadWith(load: () => Promise<boolean>): Promise<boolean> {
    current.value = false
    const missing = due
    due = false
    const loaded = await load()
    // What a failed load was to bring in is still missing.
    due ||= missing && !loaded
    void ask()
    return loaded
  }

  const outdated = computed<'' | 'commits' | 'details'>(() => {
    const [on, off] = [summary.value, now.value]
    if (!on || !off) return ''
    if (on.head_sha !== off.head_sha) return 'commits'
    return on.base_branch !== off.base_branch || on.title !== off.title || on.state !== off.state || on.is_draft !== off.is_draft ? 'details' : ''
  })
  const state = computed(() => now.value?.state ?? summary.value?.state)
  const isDraft = computed(() => now.value?.is_draft ?? summary.value?.is_draft)
  const conflicted = computed(() => {
    const live = now.value
    // GitHub works mergeability out again after every push, and says "unknown" until it has.
    return live && live.mergeable !== 'unknown' ? live.has_conflicts : !!summary.value?.has_conflicts
  })
  const checks = computed(() => status.value?.checks)

  return { outdated, state, isDraft, conflicted, checks, loadWith }
}
