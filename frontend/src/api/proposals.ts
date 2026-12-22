import { call, CallError, seg } from '@/lib/platform/http'
import type * as model from '@/types/model'
import type { PRId } from '@/types/pr'

/** The replies agents proposed, newest first: those on pr, or on every pull request without one; status "" is any. */
export async function ListProposals(pr: PRId | null, status: string): Promise<model.ReplyProposal[]> {
  const query = new URLSearchParams({ status })
  if (pr) {
    query.set('owner', pr.owner)
    query.set('repo', pr.repo)
    query.set('number', String(pr.number))
  }
  try {
    return await call<model.ReplyProposal[]>('GET', `/proposals?${query}`)
  } catch (err) {
    // The app follows a gitura server from before reply proposals, so no agent can have made any.
    if (err instanceof CallError && err.status === 404) return []
    throw err
  }
}

/** Posts body as the user's reply to the proposal's thread, resolving the thread too with resolve. */
export function PostProposal(id: string, body: string, resolve: boolean): Promise<model.PostedProposal> {
  return call('POST', `/proposals/${seg(id)}/post`, { body, resolve })
}

/** Drops a proposal without posting it. */
export function DiscardProposal(id: string): Promise<void> {
  return call('DELETE', `/proposals/${seg(id)}`)
}
