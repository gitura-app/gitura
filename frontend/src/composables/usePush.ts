import { computed, onMounted, onUnmounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { GetAuthState } from '@/api/auth'
import { GetPushKey, SubscribePush, UnsubscribePush } from '@/api/push'
import { useAuth } from '@/composables/useAuth'
import { errorMessage } from '@/lib/utils'

function decodeKey(key: string): Uint8Array<ArrayBuffer> {
  const base64 = key.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (key.length % 4)) % 4)
  return Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))
}

function pushSupported(): boolean {
  return typeof navigator !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
}

async function browserSubscription(): Promise<PushSubscription | null> {
  if (!pushSupported()) return null
  const registration = await navigator.serviceWorker.getRegistration('/')
  return (await registration?.pushManager.getSubscription()) ?? null
}

/**
 * Unsubscribes this browser when its push subscription isn't the signed-in user's, so a previous account's
 * notices stop arriving here. Unsubscribing ends the endpoint, and the server drops it on the next failed send.
 */
export async function dropForeignPushSubscription(): Promise<void> {
  const existing = await browserSubscription()
  if (!existing) return
  const answer = await GetPushKey(existing.endpoint)
  // With push off on the server, subscribed is false for every endpoint, this account's too.
  if (answer.public_key && !answer.subscribed) await existing.unsubscribe()
}

/** Turns push off for this browser before signing out. */
export async function turnOffPushHere(): Promise<void> {
  const existing = await browserSubscription()
  if (!existing) return
  try {
    await UnsubscribePush(existing.endpoint)
  } finally {
    await existing.unsubscribe()
  }
}

/** Web push for this browser in the server build: whether it's on, why it can't be, and the switch. */
export function usePush() {
  const supported = pushSupported()
  // null until the server answers.
  const key = ref<string | null>(null)
  const subscription = ref<PushSubscription | null>(null)
  const permission = ref<NotificationPermission>(supported ? Notification.permission : 'default')
  const busy = ref(false)
  const { authState } = useAuth()
  let mounted = true
  onUnmounted(() => (mounted = false))

  const blocked = computed(() => {
    if (key.value === '') return 'Push notifications are off on this server.'
    if (!supported) return 'This browser can’t show push notifications.'
    if (permission.value === 'denied') return 'Your browser blocks notifications from this site. Allow them in its site settings.'
    return ''
  })

  onMounted(async () => {
    try {
      const existing = await browserSubscription()
      const answer = await GetPushKey(existing?.endpoint)
      key.value = answer.public_key
      // App drops a subscription that belongs to another account.
      subscription.value = answer.subscribed ? existing : null
    } catch (e: unknown) {
      toast.error('Could not check push notifications: ' + errorMessage(e))
    }
  })

  async function enable(publicKey: string): Promise<void> {
    // Asked first, while the click still counts as a user gesture.
    const asked = Notification.requestPermission()
    const login = authState.value.login
    let created: PushSubscription | null = null
    try {
      await navigator.serviceWorker.register('/sw.js', { scope: '/' })
      permission.value = await asked
      if (permission.value !== 'granted') return
      // register() can resolve while the worker is still installing, and subscribe() needs an active one.
      const registration = await navigator.serviceWorker.ready
      if (!mounted) return
      // The switch is off, so a subscription already here isn't saved for this account; a fresh endpoint is.
      await (await registration.pushManager.getSubscription())?.unsubscribe()
      created = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: decodeKey(publicKey) })
      // Another tab may have signed in someone else while the worker activated; only who clicked opts in.
      const now = await GetAuthState()
      if (!mounted || !now.is_authenticated || now.login !== login) {
        await created.unsubscribe()
        return
      }
      await SubscribePush(created.toJSON())
      subscription.value = created
    } catch (e: unknown) {
      // A subscription the server never saved would leave the switch off but the browser subscribed.
      await created?.unsubscribe().catch(() => false)
      toast.error('Could not turn on push notifications: ' + errorMessage(e))
    }
  }

  async function disable(): Promise<void> {
    try {
      // Another tab may have re-enabled push with a new endpoint since this one loaded.
      await turnOffPushHere()
      subscription.value = null
    } catch (e: unknown) {
      toast.error('Could not turn off push notifications: ' + errorMessage(e))
    }
  }

  async function setPush(on: boolean): Promise<void> {
    if (busy.value || !key.value || (on && blocked.value)) return
    busy.value = true
    try {
      if (on) await enable(key.value)
      else if (subscription.value) await disable()
    } finally {
      busy.value = false
    }
  }

  const on = computed(() => subscription.value !== null)
  // A blocked browser can still turn off a subscription it already has.
  const disabled = computed(() => key.value === null || busy.value || (!on.value && !!blocked.value))
  return { on, disabled, blocked, setPush }
}
