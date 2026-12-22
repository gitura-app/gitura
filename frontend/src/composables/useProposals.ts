import { onScopeDispose, reactive, ref, shallowRef, type InjectionKey, type Ref, type ShallowRef } from 'vue'
import { DiscardProposal, ListProposals, PostProposal } from '@/api/proposals'
import { onEvent } from '@/lib/platform/events'
import { prKey, samePR } from '@/lib/pr/prKey'
import { errorMessage } from '@/lib/utils'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

/** What the user changed of a proposed reply; `at` is the created_at of the draft they changed, which a revision moves. */
export interface ProposalEdit {
  at: string
  body?: string
  resolve?: boolean
}

/** Unposted edits by proposal ID, shared by every view of a proposal and kept while the app runs. */
export const proposalEdits = reactive<Record<string, ProposalEdit>>({})

/** Proposals a post or discard from here is on its way for, by ID. */
const sending = reactive<Record<string, true>>({})

/** Called with a reply just posted, so the page around the thread shows it. */
export const PROPOSAL_POSTED: InjectionKey<(posted: model.PostedProposal) => void> = Symbol('proposalPosted')

const waits = (p: model.ReplyProposal) => p.status === 'open' || p.status === 'posting'

/** Whether an update is about pr; one that names no pull request may be about any. */
const concerns = (update: model.ProposalUpdate, pr: PRId) => !update.number || samePR(update, pr)

interface Store {
  proposals: ShallowRef<model.ReplyProposal[]>
  error: Ref<string>
  load: () => Promise<void>
  close: () => void
  users: number
}

const stores = new Map<string, Store>()

function openStore(pr: PRId): Store {
  const proposals = shallowRef<model.ReplyProposal[]>([])
  const error = ref('')
  let latest = 0
  async function load(): Promise<void> {
    const at = ++latest
    try {
      const list = await ListProposals(pr, '')
      if (at !== latest) return
      proposals.value = list.filter(waits)
      error.value = ''
    } catch (err) {
      if (at === latest) error.value = errorMessage(err)
    }
  }
  const close = onEvent<model.ProposalUpdate>('proposal:updated', (update) => {
    if (concerns(update, pr)) void load()
  })
  void load()
  return { proposals, error, load, close, users: 0 }
}

/** The replies agents propose on pr that wait on the user, one store for every component that asks. */
export function useProposals(pr: PRId) {
  const key = prKey(pr).toLowerCase()
  let store = stores.get(key)
  if (!store) stores.set(key, (store = openStore(pr)))
  const { proposals, error, load, close } = store
  const own = store
  own.users++
  onScopeDispose(() => {
    if (--own.users) return
    close()
    stores.delete(key)
  })

  /** Runs call for proposal id, one at a time; the list is read again when it fails, as it may be handled elsewhere. */
  async function send<T>(id: string, call: () => Promise<T>): Promise<T> {
    sending[id] = true
    try {
      const done = await call()
      delete proposalEdits[id]
      proposals.value = proposals.value.filter((p) => p.id !== id)
      return done
    } catch (err) {
      await load()
      throw err
    } finally {
      delete sending[id]
    }
  }

  return {
    proposals,
    error,
    reload: load,
    isWaiting: (id: string) => proposals.value.some((p) => p.id === id),
    proposalFor: (rootId: number) => proposals.value.find((p) => p.thread_id === rootId),
    isSending: (id: string) => !!sending[id],
    post: (id: string, body: string, resolve: boolean) => send(id, () => PostProposal(id, body, resolve)),
    discard: (id: string) => send(id, () => DiscardProposal(id)),
  }
}

/** How many proposed replies wait on the user, by lower-case prKey. A failed read keeps the last counts, which are hints. */
export function useProposalCounts(): ShallowRef<Map<string, number>> {
  const counts = shallowRef(new Map<string, number>())
  let latest = 0
  async function load(): Promise<void> {
    const at = ++latest
    try {
      const list = await ListProposals(null, 'open')
      if (at !== latest) return
      const next = new Map<string, number>()
      for (const p of list) next.set(prKey(p).toLowerCase(), (next.get(prKey(p).toLowerCase()) ?? 0) + 1)
      counts.value = next
    } catch {
      // The pull request itself says when its proposals can't be read.
    }
  }
  void load()
  onScopeDispose(onEvent<model.ProposalUpdate>('proposal:updated', () => void load()))
  return counts
}
