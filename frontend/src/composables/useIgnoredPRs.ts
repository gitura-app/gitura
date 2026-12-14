import { readonly, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import { GetIgnoredPRs, IgnorePR, UnignorePR } from '@/api/preferences'
import { errorMessage } from '@/lib/utils'

/** "owner/repo" hides a repository's pull requests, "owner/repo#12" one pull request. */
const state = shallowRef<string[]>([])
/** Counts edits, so a list read or saved before the latest edit is not shown over it. */
let edits = 0

/** Rereads the list, which another window or tab may have changed. */
export async function loadIgnoredPRs(): Promise<void> {
  const at = edits
  try {
    const list = await GetIgnoredPRs()
    if (at === edits) state.value = list
  } catch {
    // An unreadable list hides nothing.
  }
}

// The backend adds or removes one entry, so an edit made before the list loaded, or in another view, loses nothing.
async function edit(optimistic: string[], save: () => Promise<string[]>): Promise<void> {
  const at = ++edits
  state.value = optimistic
  try {
    const saved = await save()
    if (at === edits) state.value = saved
  } catch (e: unknown) {
    toast.error('Could not save ignored pull requests: ' + errorMessage(e))
    if (at === edits) await loadIgnoredPRs()
  }
}

export function ignorePR(entry: string): Promise<void> {
  return edit([...state.value, entry], () => IgnorePR(entry))
}

export function unignorePR(entry: string): Promise<void> {
  return edit(state.value.filter((e) => e !== entry), () => UnignorePR(entry))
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
