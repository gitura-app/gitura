import { ref, watch } from 'vue'
import type { Ref } from 'vue'
import { toast } from 'vue-sonner'
import { ListGuides, TakeGuideOpen } from '@/api/guide'
import { ListGrills, TakeGrillOpen } from '@/api/grill'
import { CountOpenInboxItems } from '@/api/inbox'
import { onEvent } from '@/lib/platform/events'
import { useAuth } from '@/composables/useAuth'
import type { AppPage } from '@/composables/usePageMotion'

/**
 * What agents do while the app runs, as the shell sees it: the inbox badge, whether the rail shows guided reviews and
 * design grills, and opening the guided review or design grill an agent starts. A --focus window (`focused` not false)
 * leaves all but the badge to the main window.
 */
export function useAgentActivity(
  focused: Readonly<Ref<boolean | null>>,
  currentPage: Readonly<Ref<AppPage>>,
  open: { guide: (id: string) => void; grill: (id: string) => void },
) {
  const { authState } = useAuth()

  // The rail's badge: inbox items waiting on the user. Items posted by scripts or agents while the app runs arrive through inbox:updated.
  const inboxCount = ref(0)
  let latestCount = 0
  async function countInbox() {
    if (!authState.value.is_authenticated) return
    const seq = ++latestCount
    try {
      const n = await CountOpenInboxItems()
      if (seq === latestCount) inboxCount.value = n
    } catch {
      // The badge is a hint; the inbox page reports a database it can't read.
    }
  }
  watch(() => authState.value.is_authenticated, () => void countInbox())
  onEvent('inbox:updated', () => void countInbox())

  // An agent started a guided review. A review in progress is not swapped out from under the user: they get a toast instead.
  async function openAgentGuide() {
    if (!authState.value.is_authenticated || focused.value !== false) return
    const id = await TakeGuideOpen()
    if (!id) return
    if (currentPage.value === 'review' || currentPage.value === 'local' || currentPage.value === 'guide') toast('An agent started a guided review', { action: { label: 'Open', onClick: () => open.guide(id) } })
    else open.guide(id)
  }
  watch([() => authState.value.is_authenticated, focused], openAgentGuide)
  onEvent('guide:open', () => void openAgentGuide())

  // An agent started a design grill. Work in progress is not swapped out from under the user: they get a toast instead.
  async function openAgentGrill() {
    if (!authState.value.is_authenticated || focused.value !== false) return
    const id = await TakeGrillOpen()
    if (!id) return
    if (currentPage.value === 'review' || currentPage.value === 'local' || currentPage.value === 'guide' || currentPage.value === 'grill') toast('An agent started a design grill', { action: { label: 'Open', onClick: () => open.grill(id) } })
    else open.grill(id)
  }
  watch([() => authState.value.is_authenticated, focused], openAgentGrill)
  onEvent('grill:open', () => void openAgentGrill())

  const hasGrills = ref(false)
  async function checkGrills() {
    if (!authState.value.is_authenticated || focused.value !== false) return
    try {
      hasGrills.value = (await ListGrills()).length > 0
    } catch {
      // Fail open so the grills page stays reachable.
      hasGrills.value = true
    }
  }
  watch([() => authState.value.is_authenticated, focused], checkGrills)
  onEvent('grill:updated', () => void checkGrills())

  const hasGuides = ref(false)
  async function checkGuides() {
    if (!authState.value.is_authenticated || focused.value !== false) return
    try {
      hasGuides.value = (await ListGuides()).length > 0
    } catch {
      // Fail open so the guided reviews page stays reachable.
      hasGuides.value = true
    }
  }
  watch([() => authState.value.is_authenticated, focused], checkGuides)
  onEvent('guide:updated', () => void checkGuides())

  return { inboxCount, hasGrills, hasGuides }
}
