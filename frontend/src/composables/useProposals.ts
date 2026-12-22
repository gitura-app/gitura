import { onScopeDispose, reactive, ref, shallowRef, type InjectionKey, type Ref, type ShallowRef } from 'vue'
import { DiscardProposal, ListProposals, PostProposal } from '@/api/proposals'
import { onEvent } from '@/lib/platform/events'
import { prMapKey, samePR } from '@/lib/pr/prKey'
import { errorMessage } from '@/lib/utils'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

/** What the user changed of a proposed reply; `at` is the created_at of the draft they changed, which a revision moves. */
export interface ProposalEdit {
  at: string
  /** The thread it answers, on the pull request with this prMapKey: the edit can outlive the proposal. */
  pr: string
  thread_id: number
  body?: string
  resolve?: boolean
}

/** Unposted edits by proposal ID, shared by every view of a proposal and kept while the app runs. */
export const proposalEdits = reactive<Record<string, ProposalEdit>>({})

/** Drops every edit, for the next account to sign in. */
export function forgetProposalEdits(): void {
  for (const id of Object.keys(proposalEdits)) delete proposalEdits[id]
}

/** Proposals a post or discard from here is on its way for, by ID. */
const sending = reactive<Record<string, true>>({})

/** Called with a reply just posted, so the page around the thread shows it. */
export const PROPOSAL_POSTED: InjectionKey<(posted: model.PostedProposal) => void> = Symbol('proposalPosted')

const waits = (p: model.ReplyProposal) => p.status === 'open' || p.status === 'posting'

/** Whether an update is about pr; one that names no pull request may be about any. */
const concerns = (update: model.ProposalUpdate, pr: PRId) => !update.number || samePR(update, pr)

interface Store {
  proposals: ShallowRef<model.ReplyProposal[]>
  /** Whether the list was read at least once. */
  loaded: Ref<boolean>
  error: Ref<string>
  /** Reads the list again and resolves to every proposal, finished ones too; null when that failed. */
  load: () => Promise<model.ReplyProposal[] | null>
  close: () => void
  users: number
}

const stores = new Map<string, Store>()

function openStore(pr: PRId): Store {
  const proposals = shallowRef<model.ReplyProposal[]>([])
  const error = ref('')
  const loaded = ref(false)
  let latest = 0
  async function load(): Promise<model.ReplyProposal[] | null> {
    const at = ++latest
    try {
      const list = await ListProposals(pr, '')
      // Text that reached GitHub is no unsent edit, also when the answer to posting it was lost.
      for (const p of list) if (p.status === 'posted' && proposalEdits[p.id]?.body === p.body) delete proposalEdits[p.id]
      if (at === latest) {
        proposals.value = list.filter(waits)
        loaded.value = true
        error.value = ''
      }
      return list
    } catch (err) {
      if (at === latest) error.value = errorMessage(err)
      return null
    }
  }
  const close = onEvent<model.ProposalUpdate>('proposal:updated', (update) => {
    if (concerns(update, pr)) void load()
  })
  void load()
  return { proposals, loaded, error, load, close, users: 0 }
}

/** The replies agents propose on pr that wait on the user, one store for every component that asks. */
export function useProposals(pr: PRId) {
  const key = prMapKey(pr)
  let store = stores.get(key)
  if (!store) stores.set(key, (store = openStore(pr)))
  const { proposals, loaded, error, load, close } = store
  const own = store
  own.users++
  onScopeDispose(() => {
    if (--own.users) return
    close()
    stores.delete(key)
  })

  /**
   * Runs call for proposal id. When it fails the list is read again, and landed says from the proposal as it is now what
   * call would have answered, in case only the answer was lost.
   */
  async function send<T>(id: string, call: () => Promise<T>, landed: (now: model.ReplyProposal) => { done: T } | null): Promise<T> {
    sending[id] = true
    try {
      const done = await call()
      delete proposalEdits[id]
      proposals.value = proposals.value.filter((p) => p.id !== id)
      return done
    } catch (err) {
      const now = (await load())?.find((p) => p.id === id)
      const outcome = now && landed(now)
      if (!outcome) throw err
      delete proposalEdits[id]
      return outcome.done
    } finally {
      delete sending[id]
    }
  }

  return {
    proposals,
    loaded,
    error,
    reload: load,
    isWaiting: (id: string) => proposals.value.some((p) => p.id === id),
    proposalFor: (rootId: number) => proposals.value.find((p) => p.thread_id === rootId),
    isSending: (id: string) => !!sending[id],
    // A recovered post doesn't say whether its thread was resolved, so the page reads that from GitHub.
    post: (id: string, body: string, resolve: boolean) => send<model.PostedProposal>(id, () => PostProposal(id, body, resolve), (now) => (now.status === 'posted' && now.body === body ? { done: { proposal: { ...now, resolve: false } } } : null)),
    discard: (id: string) => send<void>(id, () => DiscardProposal(id), (now) => (now.status === 'discarded' ? { done: undefined } : null)),
  }
}

/** How many proposed replies wait on the user, by prMapKey. A failed read keeps the last counts, which are hints. */
export function useProposalCounts(): ShallowRef<Map<string, number>> {
  const counts = shallowRef(new Map<string, number>())
  let latest = 0
  async function load(): Promise<void> {
    const at = ++latest
    try {
      const list = await ListProposals(null, 'open')
      if (at !== latest) return
      const next = new Map<string, number>()
      for (const p of list) next.set(prMapKey(p), (next.get(prMapKey(p)) ?? 0) + 1)
      counts.value = next
    } catch {
      // The pull request itself says when its proposals can't be read.
    }
  }
  void load()
  onScopeDispose(onEvent<model.ProposalUpdate>('proposal:updated', () => void load()))
  return counts
}
