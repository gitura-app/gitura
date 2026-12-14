import { readonly, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import { GetIgnoredPRs, SetIgnoredPRs } from '@/api/preferences'
import { errorMessage } from '@/lib/utils'

/** "owner/repo" hides a repository's pull requests, "owner/repo#12" one pull request. */
const state = shallowRef<string[]>([])

/** Rereads the list, which another window or tab may have changed. */
export async function loadIgnoredPRs(): Promise<void> {
  try {
    state.value = await GetIgnoredPRs()
  } catch {
    // An unreadable list hides nothing.
  }
}

// Saves run one at a time: each writes the whole list, so overlapping writes could land out of order.
let saving: Promise<unknown> = Promise.resolve()

async function save(next: string[]): Promise<void> {
  const before = state.value
  state.value = next
  const done = saving.then(() => SetIgnoredPRs(next))
  saving = done.catch(() => {})
  try {
    await done
  } catch (e: unknown) {
    if (state.value === next) state.value = before
    toast.error('Could not save ignored pull requests: ' + errorMessage(e))
  }
}

export function ignorePR(entry: string): Promise<void> {
  return state.value.includes(entry) ? Promise.resolve() : save([...state.value, entry])
}

export function unignorePR(entry: string): Promise<void> {
  return save(state.value.filter((e) => e !== entry))
}

/** Whether pr is ignored, by itself or through its repository. GitHub names are case-insensitive. */
export function isIgnoredPR(pr: { owner: string; repo: string; number: number }): boolean {
  const repo = `${pr.owner}/${pr.repo}`.toLowerCase()
  const one = `${repo}#${pr.number}`
  return state.value.some((e) => {
    const entry = e.toLowerCase()
    return entry === repo || entry === one
  })
}

export function useIgnoredPRs() {
  return { ignoredPRs: readonly(state) }
}
