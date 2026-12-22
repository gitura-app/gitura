import { onScopeDispose, shallowReactive, watch, type Ref } from 'vue'
import { PRStatuses } from '@/api/pr'
import { onEvent } from '@/lib/platform/events'
import { prKey } from '@/lib/pr/prKey'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

/** The most pull requests one call may name. */
const MAX_STATUSES = 100

const keyOf = (pr: PRId) => prKey(pr).toLowerCase()

/**
 * The checks and unresolved threads of the listed PRs, by lower-case prKey, read once the rows are on screen. Rows a filter
 * brings in are asked for then; `renew` has every row asked for again at the list's next change.
 */
export function useRowStatuses(rows: Readonly<Ref<readonly PRId[]>>) {
  const statuses = shallowReactive(new Map<string, model.PRStatus>())
  const asked = new Set<string>()

  async function ask(prs: PRId[]): Promise<void> {
    prs.forEach((pr) => asked.add(keyOf(pr)))
    try {
      const { prs: found } = await PRStatuses(prs.map(({ owner, repo, number }) => ({ owner, repo, number })), false)
      for (const s of found) if (s) statuses.set(keyOf(s), s)
    } catch {
      // The rows read fine without it, and the list's next refresh asks again.
    }
  }
  watch(rows, (list) => {
    const missing = list.filter((pr) => !asked.has(keyOf(pr)))
    for (let i = 0; i < missing.length; i += MAX_STATUSES) void ask(missing.slice(i, i + MAX_STATUSES))
  }, { flush: 'post', immediate: true })
  onScopeDispose(onEvent<model.PRUpdate>('pr:updated', ({ status }) => {
    if (asked.has(keyOf(status))) statuses.set(keyOf(status), status)
  }))

  return { statuses, renew: () => asked.clear() }
}
