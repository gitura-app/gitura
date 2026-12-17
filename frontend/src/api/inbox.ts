import { call, seg } from '@/lib/platform/http'
import type * as model from '@/types/model'

/** Every inbox item, newest post first, without their logs. */
export function ListInboxItems(): Promise<model.InboxItem[]> {
  return call('GET', '/inbox/items')
}

/** An inbox item with its log. */
export function GetInboxItem(id: string): Promise<model.InboxItem> {
  return call('GET', `/inbox/items/${seg(id)}`)
}

/** How many inbox items wait on the user. */
export function CountOpenInboxItems(): Promise<number> {
  return call('GET', '/inbox/count')
}

/** Sends the user's response to an item's agent: the action actionID, the free text, or both. */
export function RespondInboxItem(id: string, actionID: string, text: string): Promise<model.InboxItem> {
  return call('POST', `/inbox/items/${seg(id)}/respond`, { action_id: actionID, text })
}

/** Marks an item done without sending its agent anything. */
export function DismissInboxItem(id: string): Promise<void> {
  return call('POST', `/inbox/items/${seg(id)}/dismiss`)
}

/** Stops the reply command an agent's machine runs, or is yet to run, for an item. */
export function StopInboxReply(id: string): Promise<void> {
  return call('POST', `/inbox/items/${seg(id)}/stop`)
}
