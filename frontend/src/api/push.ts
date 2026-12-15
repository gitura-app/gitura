import { call } from '@/lib/http'

/** The server's VAPID public key, base64url; empty when the server has web push off. */
export function GetPushKey(): Promise<{ public_key: string }> {
  return call('GET', '/push')
}

/** Saves this browser's push subscription for the signed-in user. */
export function SubscribePush(subscription: PushSubscriptionJSON): Promise<void> {
  return call('POST', '/push/subscriptions', subscription)
}

/** Forgets the push subscription at endpoint. */
export function UnsubscribePush(endpoint: string): Promise<void> {
  return call('DELETE', `/push/subscriptions?endpoint=${encodeURIComponent(endpoint)}`)
}
