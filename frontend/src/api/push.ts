import { call } from '@/lib/platform/http'

/**
 * The server's VAPID public key, base64url (empty when the server has web push off), and whether endpoint is
 * enrolled for the signed-in user.
 */
export function GetPushKey(endpoint?: string): Promise<{ public_key: string; subscribed: boolean }> {
  return call('GET', endpoint ? `/push?endpoint=${encodeURIComponent(endpoint)}` : '/push')
}

/** Saves this browser's push subscription for the signed-in user. */
export function SubscribePush(subscription: PushSubscriptionJSON): Promise<void> {
  return call('POST', '/push/subscriptions', subscription)
}

/** Forgets the push subscription at endpoint. */
export function UnsubscribePush(endpoint: string): Promise<void> {
  return call('DELETE', `/push/subscriptions?endpoint=${encodeURIComponent(endpoint)}`)
}
