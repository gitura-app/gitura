import { ref, watch } from 'vue'
import { GetPRStack } from '@/api/pr'
import { errorMessage } from '@/lib/utils'
import type * as model from '@/types/model'
import type { PRId, PRRef } from '@/types/pr'

/**
 * The GitHub stack pr() is in, bottom first, fetched each time wanted() turns true and kept while it is false, so what
 * shows it can animate out. stack is null until loaded.
 */
export function usePRStack(wanted: () => boolean, pr: () => PRId) {
  const stack = ref<model.StackedPR[] | null>(null)
  const error = ref('')
  watch(wanted, async (want, _, onCleanup) => {
    if (!want) return
    stack.value = null
    error.value = ''
    let stale = false
    onCleanup(() => { stale = true })
    try {
      const prs = await GetPRStack(pr())
      if (!stale) stack.value = prs
    } catch (err) {
      if (!stale) error.value = errorMessage(err)
    }
  })
  return { stack, error }
}

/** The review to open for item, of the stack pr is in. */
export function stackedRef(pr: PRId, item: model.StackedPR): PRRef {
  return { owner: pr.owner, repo: pr.repo, number: item.number, title: item.title, state: item.state, is_draft: item.is_draft, html_url: item.html_url }
}
