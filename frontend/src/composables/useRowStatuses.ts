import { onScopeDispose, shallowReactive, watch, type Ref } from 'vue'
import { PRStatuses } from '@/api/pr'
import { onEvent } from '@/lib/platform/events'
import { prMapKey } from '@/lib/pr/prKey'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

/** The most pull requests one call may name. */
const MAX_STATUSES = 100

/**
 * The checks and unresolved threads of the listed PRs, by prMapKey, read once the rows are on screen. Rows a filter
 * brings in are asked for then; `renew` has every row asked for again at the list's next change.
 */
export function useRowStatuses(rows: Readonly<Ref<readonly PRId[]>>) {
  const statuses = shallowReactive(new Map<string, model.PRStatus>())
  const asked = new Set<string>()
  // Counts each row's reads and events: an answer that something newer overtook is dropped.
  const latest = new Map<string, number>()
  function next(key: string): number {
    const at = (latest.get(key) ?? 0) + 1
    latest.set(key, at)
    return at
  }

  async function ask(prs: PRId[]): Promise<void> {
    const reads = new Map(prs.map((pr) => [prMapKey(pr), next(prMapKey(pr))]))
    reads.forEach((_, key) => asked.add(key))
    try {
      const { prs: found } = await PRStatuses(prs.map(({ owner, repo, number }) => ({ owner, repo, number })), false)
      for (const s of found) if (s && latest.get(prMapKey(s)) === reads.get(prMapKey(s))) statuses.set(prMapKey(s), s)
    } catch {
      // The rows read fine without it, and the list's next refresh asks again.
    }
  }
  watch(rows, (list) => {
    const missing = list.filter((pr) => !asked.has(prMapKey(pr)))
    for (let i = 0; i < missing.length; i += MAX_STATUSES) void ask(missing.slice(i, i + MAX_STATUSES))
  }, { flush: 'post', immediate: true })
  onScopeDispose(onEvent<model.PRUpdate>('pr:updated', ({ status }) => {
    const key = prMapKey(status)
    if (!asked.has(key)) return
    next(key)
    statuses.set(key, status)
  }))

  return { statuses, renew: () => asked.clear() }
}
