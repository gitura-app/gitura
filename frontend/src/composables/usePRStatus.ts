import { onScopeDispose, shallowRef, watch } from 'vue'
import { useDocumentVisibility, useIntervalFn } from '@vueuse/core'
import { PRStatuses } from '@/api/pr'
import { onEvent } from '@/lib/platform/events'
import { samePR } from '@/lib/pr/prKey'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

/** The backend watches a PR for 10 minutes after it is asked to. */
const RENEW_MS = 5 * 60_000

/**
 * pr's status on GitHub, kept current by the backend while `shown()` and the browser tab is visible. `ask` reads it again
 * now. A failed read keeps the last status: the page works without one, and the next turn asks again.
 */
export function usePRStatus(pr: PRId, shown: () => boolean) {
  const status = shallowRef<model.PRStatus | null>(null)
  const visibility = useDocumentVisibility()
  const watched = () => shown() && visibility.value === 'visible'

  // Counts reads and events: an answer that something newer overtook is dropped.
  let latest = 0
  async function ask(): Promise<void> {
    if (!watched()) return
    const at = ++latest
    try {
      const next = (await PRStatuses([pr], true)).prs[0]
      if (next && at === latest) status.value = next
    } catch {
      // The next turn asks again.
    }
  }
  const renew = useIntervalFn(ask, RENEW_MS, { immediate: false })
  watch(watched, (on) => {
    if (!on) return renew.pause()
    void ask()
    renew.resume()
  }, { immediate: true })
  onScopeDispose(onEvent<model.PRUpdate>('pr:updated', (update) => {
    if (!samePR(update, pr)) return
    latest++
    status.value = update.status
  }))

  return { status, ask }
}
