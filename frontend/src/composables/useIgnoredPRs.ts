import { readonly, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import { GetIgnoredPRs, IgnorePR, UnignorePR } from '@/api/preferences'
import { errorMessage } from '@/lib/utils'

/** "owner/repo" hides a repository's pull requests, "owner/repo#12" one pull request. */
const state = shallowRef<string[]>([])
/** The list the backend last answered with; a failed save falls back to it. */
let confirmed: string[] = []
// Reads and saves run one at a time in the order asked, so Undo reaches the backend after its ignore, and a read
// can't answer with a list older than a save that finished before it.
let queue: Promise<unknown> = Promise.resolve()
/** Edits not yet answered; their optimistic changes stay on screen until the last one answers. */
let pending = 0
/** Counts sign-outs: a read or save that answers after one belongs to the previous account and is dropped. */
let session = 0

function enqueue<T>(op: () => Promise<T>): Promise<T> {
  const run = queue.then(op)
  queue = run.catch(() => {})
  return run
}

/** Rereads the list, which another window or tab may have changed. */
export function loadIgnoredPRs(): Promise<void> {
  const at = session
  return enqueue(async () => {
    try {
      const list = await GetIgnoredPRs()
      if (at !== session) return
      confirmed = list
      if (!pending) state.value = list
    } catch {
      // An unreadable list hides nothing.
    }
  })
}

// The backend adds or removes one entry, so an edit made before the list loaded, or in another view, loses nothing.
/** Resolves to whether the backend saved the edit. */
async function edit(optimistic: string[], save: () => Promise<string[]>): Promise<boolean> {
  const at = session
  pending++
  state.value = optimistic
  let saved: string[] | null = null
  let failure: unknown = null
  try {
    saved = await enqueue(save)
  } catch (e: unknown) {
    failure = e
  }
  if (at !== session) return false
  if (saved) confirmed = saved
  else toast.error('Could not save ignored pull requests: ' + errorMessage(failure))
  if (--pending) return saved !== null
  if (saved) {
    state.value = saved
    return true
  }
  state.value = confirmed
  await loadIgnoredPRs()
  return false
}

/** Forgets the list, so the next account starts from its own. */
export function clearIgnoredPRs(): void {
  session++
  pending = 0
  state.value = confirmed = []
}

export function ignorePR(entry: string): Promise<boolean> {
  return edit([...state.value, entry], () => IgnorePR(entry))
}

export function unignorePR(entry: string): Promise<boolean> {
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
