<template>
  <!-- Toaster must live outside the overflow-hidden root div; fixed positioning
       in WebKit (Wails) is clipped by overflow:hidden ancestors. Vue 3 fragments
       allow multiple root elements. -->
  <Toaster :position="mobile ? 'top-center' : 'bottom-right'" richColors />
  <div class="h-dvh flex overflow-hidden bg-background text-foreground">
    <!-- :css is off until the first auth check and while the app is revealed, so the rail is simply there then and only glides on sign-out. -->
    <Transition
      :css="authChecked && !morphing"
      enter-active-class="transition-[width] duration-slower"
      enter-from-class="w-0!"
      leave-active-class="transition-[width] duration-slow"
      leave-to-class="w-0!"
    >
      <div v-if="railLayout && !mobile" class="flex w-12 shrink-0 justify-end overflow-hidden">
        <SideRail
          :meta="navMeta"
          :guides="currentPage === 'guides' || currentPage === 'guide'"
          :grills="currentPage === 'grills' || currentPage === 'grill'"
          :has-guides="hasGuides"
          :has-grills="hasGrills"
          :inbox="currentPage === 'inbox'"
          :inbox-count="inboxCount"
          :login="authState.login"
          :avatar-src="authAvatarSrc"
          :focused="focused !== false"
          @home="goHome"
          @inbox="openInbox()"
          @guides="openGuides()"
          @grills="openGrills()"
          @settings="settingsDialogOpen = true"
          :search-shortcut="keyLabel(keybindings.quickOpen)"
          @search="searchOpen = true"
          @local="pickLocalRepo"
          @tour="importTour"
          @logout="handleLogout"
        />
      </div>
    </Transition>
    <div class="flex-1 min-w-0 flex flex-col overflow-hidden">
    <TitleStrip
      :meta="authState.is_authenticated ? navMeta : null"
      :fallback="!authState.is_authenticated ? 'gitura' : currentPage === 'guide' ? guideTitle : currentPage === 'guides' ? 'Guided reviews' : currentPage === 'grill' ? grillTitle : currentPage === 'grills' ? 'Design grills' : currentPage === 'inbox' ? 'Inbox' : !focused ? 'Pull Requests' : 'gitura'"
      :local-label="authState.is_authenticated && currentPage === 'local' ? localLabel : undefined"
      :focused="focused !== false"
      :back-label="mobile && currentPage === 'guide' ? 'Back to guided reviews' : mobile && currentPage === 'grill' ? 'Back to design grills' : undefined"
      @open-pr="openPRInBrowser"
      @back="goBack"
    />

    <!-- Page routing: every page sits in the one grid cell, so the leaving page keeps its box while it fades out over the entering one. -->
    <main class="relative grid flex-1 grid-cols-1 grid-rows-1 overflow-hidden" data-vt-page>
      <!-- :css is off while a view transition makes the change, or the page would animate twice. -->
      <Transition
        :css="!morphing"
        :enter-active-class="PAGE_MOTION[pageMotion].enter"
        :leave-active-class="PAGE_MOTION[pageMotion].leave"
        @before-leave="(el) => pageScroll.set(el, el.scrollTop)"
        @enter="(el) => (el.scrollTop = pageScroll.get(el) ?? 0)"
      >
        <!-- Keeps PRListPage's scroll position and filter state while a review is open; emptied on sign-out. -->
        <KeepAlive :include="railLayout ? 'PRListPage' : []">
          <PageState v-if="page === 'boot'" :class="cell" loading="Starting gitura…" />
          <AuthPage v-else-if="page === 'auth'" :class="cell" />
          <PRListPage
            v-else-if="page === 'prList' && focused === false"
            :class="cell"
            :pr-updates="prUpdates"
            @open-review="handleOpenReview"
          />
          <PRReviewPage
            v-else-if="page === 'review' && selectedPRItem"
            :key="prKey(selectedPRItem)"
            :class="cell"
            :pr-item="selectedPRItem"
            @update-pr-meta="handleUpdatePRMeta"
            @close-review="focused ? quit() : handleCloseReview()"
          />
          <LocalReviewPage v-else-if="page === 'local'" :key="localPath" :class="cell" :path="localPath" />
          <GuideListPage v-else-if="page === 'guides' && focused === false" :class="cell" @open="openGuide" />
          <GuidePage
            v-else-if="page === 'guide' && guideId"
            ref="guidePage"
            :key="guideId"
            :class="cell"
            :guide-id="guideId"
            @close="openGuides()"
            @update-pr-meta="(m) => (guideMeta = m)"
            @title="(t) => (guideTitle = t)"
          />
          <GrillListPage v-else-if="page === 'grills' && focused === false" :class="cell" @open="openGrill" />
          <InboxPage v-else-if="page === 'inbox' && focused === false" :class="cell" />
          <GrillPage
            v-else-if="page === 'grill' && grillId"
            :key="grillId"
            :class="cell"
            :grill-id="grillId"
            @close="openGrills()"
            @title="(t) => (grillTitle = t)"
          />
        </KeepAlive>
      </Transition>
    </main>
    <BottomNav
      v-if="railLayout && mobile && focused === false"
      :meta="navMeta"
      :guides="currentPage === 'guides' || currentPage === 'guide'"
      :grills="currentPage === 'grills' || currentPage === 'grill'"
      :inbox="currentPage === 'inbox'"
      :inbox-count="inboxCount"
      :login="authState.login"
      :avatar-src="authAvatarSrc"
      @home="goHome"
      @inbox="openInbox()"
      @guides="openGuides()"
      @grills="openGrills()"
      @settings="settingsDialogOpen = true"
      @search="searchOpen = true"
      @tour="importTour"
      @logout="handleLogout"
    />

    <Dialog :open="settingsDialogOpen" @update:open="settingsDialogOpen = $event">
      <DialogContent class="flex h-[min(34rem,85vh)] gap-0 overflow-hidden p-0 border border-border sm:max-w-3xl *:data-[slot=dialog-close]:top-3 max-md:h-dvh max-md:max-w-none max-md:rounded-none max-md:border-0" :aria-describedby="undefined">
        <SettingsPage />
      </DialogContent>
    </Dialog>


    <PRSearchDialog v-if="railLayout && focused === false" v-model:open="searchOpen" :current="reviewNavMeta" @open-review="openFromSearch" />

    <Dialog v-model:open="zoomOpen">
      <DialogContent
        class="w-auto max-w-[95vw] sm:max-w-[95vw] p-0 border-0 bg-transparent shadow-none"
        :style="{ transformOrigin: zoomedImage?.origin }"
        :aria-describedby="undefined"
        @click="zoomOpen = false"
      >
        <DialogTitle class="sr-only">{{ zoomedImage?.alt || 'Image' }}</DialogTitle>
        <img v-if="zoomedImage?.src" :src="zoomedImage.src" :alt="zoomedImage.alt" class="max-h-[90vh] max-w-[95vw] object-contain cursor-zoom-out rounded-md" />
        <div
          v-else-if="zoomedImage?.svg"
          class="cursor-zoom-out rounded-md bg-background p-6 [&>svg]:h-auto [&>svg]:max-h-[calc(90vh-3rem)] [&>svg]:max-w-[calc(95vw-3rem)]"
          v-html="zoomedImage.svg"
        />
      </DialogContent>
    </Dialog>
    </div>
    <!-- The rim of the circle the app is revealed through: a quarter of its final size, scaled up with it. -->
    <div
      v-if="morphing === 'signin' && railLayout"
      class="vt-rim pointer-events-none fixed top-[calc(var(--vt-y)-var(--vt-r)/4)] left-[calc(var(--vt-x)-var(--vt-r)/4)] size-[calc(var(--vt-r)/2)] rounded-full border border-wow-2 shadow-[0_0_1.5rem_0.25rem_var(--color-wow-1),inset_0_0_1.5rem_0.25rem_var(--color-wow-3)]"
      aria-hidden="true"
    />
  </div>
</template>

<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { computed, nextTick, ref, reactive, onMounted, watch } from 'vue'
import { useEventListener, useLocalStorage } from '@vueuse/core'
import AuthPage from '@/pages/AuthPage.vue'
import PRListPage from '@/pages/PRListPage.vue'
import PRReviewPage from '@/pages/PRReviewPage.vue'
import LocalReviewPage from '@/pages/LocalReviewPage.vue'
import GuideListPage from '@/pages/GuideListPage.vue'
import GuidePage from '@/pages/GuidePage.vue'
import GrillListPage from '@/pages/GrillListPage.vue'
import GrillPage from '@/pages/GrillPage.vue'
import InboxPage from '@/pages/InboxPage.vue'
import SettingsPage from '@/pages/SettingsPage.vue'
import { Toaster } from '@/components/ui/sonner'
import { toast } from 'vue-sonner'
import { PageState } from '@/components/layout'
import { desktop } from '@/lib/platform/desktop'
import { ImportGuide, ListGuides, TakeGuideOpen } from '@/api/guide'
import { ListGrills, TakeGrillOpen } from '@/api/grill'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { useAuth } from '@/composables/useAuth'
import { buildAvatarProxyURL } from '@/lib/avatar'
import type { PRRef } from '@/types/pr'
import { CountOpenInboxItems } from '@/api/inbox'
import { onEvent } from '@/lib/platform/events'
import { wails } from '@/lib/platform/desktop'
import { openExternal } from '@/lib/platform/openExternal'
import { serverBuild } from '@/lib/platform/serverBuild'
import { dropForeignPushSubscription, turnOffPushHere } from '@/composables/usePush'
import SideRail from '@/components/shell/SideRail.vue'
import BottomNav from '@/components/shell/BottomNav.vue'
import TitleStrip from '@/components/shell/TitleStrip.vue'
import { canMorph, morph, morphing } from '@/components/shell/morph'
import PRSearchDialog from '@/components/pr/PRSearchDialog.vue'
import { myOpenPRs } from '@/lib/pr/prQuery'
import { clearIgnoredPRs } from '@/composables/useIgnoredPRs'
import { chordOf, keyLabel, useKeybindings } from '@/composables/useKeybindings'
import { useVimKeys } from '@/composables/useVimKeys'
import { useReviewTabs, type ReviewTab } from '@/composables/useReviewTabs'
import { useToggles } from '@/composables/useToggles'
import { useMobile } from '@/composables/useMobile'

const { authState, refreshAuthState, logout } = useAuth()
const mobile = useMobile()
const currentPage = ref<'prList' | 'review' | 'local' | 'guides' | 'guide' | 'grills' | 'grill' | 'inbox'>('prList')
const grillId = ref('')
const grillTitle = ref('Design grill')
const guideId = ref('')
const guideTitle = ref('Guided review')
// The PR a guided review's current stop shows, for the title strip and the rail's review views.
const guideMeta = ref<PRRef | null>(null)
const localPath = ref('')
const localLabel = computed(() => localPath.value.split(/[\\/]/).filter(Boolean).pop() ?? localPath.value)
const selectedPRItem = ref<PRRef | null>(null)
const reviewNavMeta = ref<PRRef | null>(null)
const settingsDialogOpen = ref(false)
const searchOpen = ref(false)
const { bindings: keybindings } = useKeybindings()
const prUpdates = reactive(new Map<string, PRRef>())
const authAvatarSrc = computed(() => buildAvatarProxyURL(authState.value.avatar_url))
const railLayout = computed(() => authState.value.is_authenticated)
// null until known, so a --focus window never mounts (and fetches) the PR list.
const focused = ref<boolean | null>(null)
// False until the saved token is verified, so a signed-in launch never shows the sign-in page.
const authChecked = ref(false)

const page = computed(() => (!authChecked.value ? 'boot' : !authState.value.is_authenticated ? 'auth' : currentPage.value))
const PAGE_DEPTH = { boot: 0, auth: 0, prList: 1, inbox: 1, guides: 1, grills: 1, review: 2, local: 2, guide: 2, grill: 2 }
// arrive and signOut are rare; the others are page changes, moved one tier faster because they repeat all day.
// hidden! takes the old page away in one frame where fading it out over the new one dropped frames.
const PAGE_MOTION = {
  arrive: { enter: 'animate-in fade-in-0 slide-in-from-bottom-2 animation-duration-slower', leave: 'animate-out fade-out-0 animation-duration-slow' },
  signOut: { enter: 'animate-in fade-in-0 slide-in-from-bottom-2 animation-duration-slower', leave: 'hidden!' },
  deeper: { enter: 'animate-in fade-in-0 slide-in-from-bottom-2', leave: 'animate-out fade-out-0 slide-out-to-top-2 animation-duration-fast' },
  back: { enter: 'animate-in fade-in-0 slide-in-from-top-2', leave: 'hidden!' },
  sibling: { enter: 'animate-in fade-in-0', leave: 'hidden!' },
}
// A kept-alive page is detached while it is away, which resets its scroll position; put it back before the enter starts.
const pageScroll = new WeakMap<Element, number>()
const cell = 'col-start-1 row-start-1 min-h-0 min-w-0'
const pageMotion = ref<keyof typeof PAGE_MOTION>('arrive')
// sync: the classes must be chosen before the render that swaps the page.
watch(
  page,
  (now, was) => {
    const step = PAGE_DEPTH[now] - PAGE_DEPTH[was]
    pageMotion.value = !PAGE_DEPTH[was] ? 'arrive' : !PAGE_DEPTH[now] ? 'signOut' : step > 0 ? 'deeper' : step < 0 ? 'back' : 'sibling'
  },
  { flush: 'sync' },
)

// The PR list row title that is the other end of the title strip title's flight (see the `page` rules below).
let flown: Element | null = null
function fly(pr: PRRef | null) {
  flown?.removeAttribute('data-vt-title')
  flown = pr && document.querySelector(`[data-pr-key="${CSS.escape(`${pr.owner}/${pr.repo}#${pr.number}`)}"] [data-pr-title]`)
  flown?.setAttribute('data-vt-title', '')
}

const guidePage = ref<InstanceType<typeof GuidePage> | null>(null)

let turns = 0
/**
 * Changes the page as the view transition `page`; `pr` is the pull request whose title flies between its row and the
 * title strip. Leaving a guided review first asks about the unsent drafts of the PR or checkout it has open.
 */
async function turnPage(back: boolean, pr: PRRef | null, change: () => void) {
  if (currentPage.value === 'guide' && guidePage.value) return guidePage.value.leave(() => void turnPageNow(back, pr, change))
  return turnPageNow(back, pr, change)
}

async function turnPageNow(back: boolean, pr: PRRef | null, change: () => void) {
  if (!canMorph()) return change()
  const turn = ++turns
  document.documentElement.toggleAttribute('data-vt-back', back)
  if (!back) fly(pr)
  await morph('page', async () => {
    change()
    if (!back) return
    await nextTick()
    fly(pr)
  })
  if (turn !== turns) return
  fly(null)
  document.documentElement.removeAttribute('data-vt-back')
}

const navMeta = computed(() => (currentPage.value === 'review' ? reviewNavMeta.value : currentPage.value === 'guide' ? guideMeta.value : null))

function openGuides() {
  if (focused.value !== false) return
  void turnPage(currentPage.value === 'guide', null, () => (currentPage.value = 'guides'))
}

function openGuide(id: string) {
  void turnPage(false, null, () => {
    guideId.value = id
    guideMeta.value = null
    currentPage.value = 'guide'
  })
}

function openInbox() {
  if (focused.value !== false) return
  void turnPage(false, null, () => (currentPage.value = 'inbox'))
}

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

function openGrills() {
  if (focused.value !== false) return
  void turnPage(currentPage.value === 'grill', null, () => (currentPage.value = 'grills'))
}

function openGrill(id: string) {
  void turnPage(false, null, () => {
    grillId.value = id
    currentPage.value = 'grill'
  })
}

/** The title strip's back arrow: a guided review or design grill goes back to its list. */
function goBack() {
  if (currentPage.value === 'guide') openGuides()
  else if (currentPage.value === 'grill') openGrills()
  else goHome()
}

// An agent started a guided review. A review in progress is not swapped out from under the user: they get a toast instead.
// A --focus window has no list to go back to, so it leaves these to the main window.
async function openAgentGuide() {
  if (!authState.value.is_authenticated || focused.value !== false) return
  const id = await TakeGuideOpen()
  if (!id) return
  if (currentPage.value === 'review' || currentPage.value === 'local' || currentPage.value === 'guide') toast('An agent started a guided review', { action: { label: 'Open', onClick: () => openGuide(id) } })
  else openGuide(id)
}
watch([() => authState.value.is_authenticated, focused], openAgentGuide)
onEvent('guide:open', () => void openAgentGuide())

// An agent started a design grill. Work in progress is not swapped out from under the user: they get a toast instead.
async function openAgentGrill() {
  if (!authState.value.is_authenticated || focused.value !== false) return
  const id = await TakeGrillOpen()
  if (!id) return
  if (currentPage.value === 'review' || currentPage.value === 'local' || currentPage.value === 'guide' || currentPage.value === 'grill') toast('An agent started a design grill', { action: { label: 'Open', onClick: () => openGrill(id) } })
  else openGrill(id)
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

function goHome() {
  if (focused.value !== false) return
  if (currentPage.value === 'review') handleCloseReview()
  else void turnPage(true, null, () => (currentPage.value = 'prList'))
}

onMounted(async () => {
  if (serverBuild()) focused.value = false
  else void desktop().then((d) => d.IsFocused()).then((f) => (focused.value = f), () => (focused.value = false))
  await refreshAuthState()
  authChecked.value = true
  if (serverBuild()) openNoticeParam()
})

interface Notice {
  kind: string
  id?: string
}

/** Opens what a notification names; a finished run has nothing to open. */
function openNotice({ kind, id }: Notice) {
  if (kind === 'inbox') openInbox()
  else if (kind === 'review' && id) openGuide(id)
  else if (kind === 'grill' && id) openGrill(id)
}

function isNotice(data: unknown): data is Notice & { type: 'notice' } {
  return typeof data === 'object' && data !== null && 'type' in data && data.type === 'notice' && 'kind' in data && typeof data.kind === 'string'
}

// The service worker opens a new tab on ?notice=kind:id when no gitura tab is open, and messages an open one.
function openNoticeParam() {
  const url = new URL(location.href)
  const notice = url.searchParams.get('notice')
  if (notice === null) return
  url.searchParams.delete('notice')
  history.replaceState(history.state, '', url)
  const at = notice.indexOf(':')
  openNotice(at < 0 ? { kind: notice } : { kind: notice.slice(0, at), id: notice.slice(at + 1) })
}
function isPing(data: unknown): boolean {
  return typeof data === 'object' && data !== null && 'type' in data && data.type === 'ping'
}
// The service worker pings before showing or opening a notice, to skip tabs that can't open one.
if (serverBuild()) navigator.serviceWorker?.addEventListener('message', (e: MessageEvent<unknown>) => {
  if (isPing(e.data) && authState.value.is_authenticated) e.ports[0]?.postMessage('ready')
  else if (isNotice(e.data)) openNotice(e.data)
})

// Opens what the command line asked for (`gitura 123`, `gitura my-branch`, `gitura --local`) once signed in.
async function openLaunch() {
  if (serverBuild() || !authState.value.is_authenticated) return
  try {
    const launch = await (await desktop()).TakeLaunch()
    const pr = launch?.pr
    if (pr) handleOpenReview({ owner: pr.owner, repo: pr.repo, number: pr.number, title: pr.title, state: pr.state, is_draft: pr.is_draft, html_url: pr.html_url })
    else if (launch?.local_path) handleOpenLocal(launch.local_path)
    else if (launch?.guide_id) openGuide(launch.guide_id)
    else if (launch?.grill_id) openGrill(launch.grill_id)
    else if (launch?.inbox) openInbox()
  } catch (e) {
    toast.error('Could not open: ' + errorMessage(e))
  }
}
watch(() => authState.value.is_authenticated, openLaunch)
if (!serverBuild()) onEvent('launch', openLaunch)

// The browser's push subscription may still belong to whoever signed in here before.
async function dropForeignPush() {
  if (!serverBuild() || !authChecked.value || !authState.value.is_authenticated) return
  try {
    await dropForeignPushSubscription()
  } catch {
    // Retried on the next load; Settings → Notifications shows push off meanwhile.
  }
}
watch([authChecked, () => authState.value.login], dropForeignPush)

async function handleLogout() {
  if (serverBuild()) {
    try {
      // A hung request must not keep the user signed in.
      await Promise.race([turnOffPushHere(), new Promise((resolve) => setTimeout(resolve, 3000))])
    } catch {
      // Signing out matters more; the next account's load drops a subscription left behind.
    }
  }
  await logout()
  if (authState.value.is_authenticated) return
  myOpenPRs.value = []
  clearIgnoredPRs()
}

const prKey = (pr: PRRef) => `${pr.owner}/${pr.repo}#${pr.number}`

function openFromSearch(item: PRRef) {
  if (currentPage.value === 'review' && reviewNavMeta.value && prKey(reviewNavMeta.value) === prKey(item)) return
  handleOpenReview(item)
}

useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if (event.defaultPrevented || !railLayout.value || focused.value !== false || chordOf(event) !== keybindings.value.quickOpen) return
  event.preventDefault()
  searchOpen.value = true
})

const { reviewTab } = useReviewTabs()
const { toggles } = useToggles()
const REVIEW_TABS: ReviewTab[] = ['overview', 'conversation', 'files']
useVimKeys({
  search: () => {
    if (railLayout.value && focused.value === false) searchOpen.value = true
  },
  back: () => {
    if (currentPage.value !== 'prList') goBack()
  },
  tab: (step) => {
    if (!navMeta.value) return
    const i = REVIEW_TABS.indexOf(reviewTab.value)
    reviewTab.value = REVIEW_TABS[(i + step + REVIEW_TABS.length) % REVIEW_TABS.length] ?? reviewTab.value
  },
  bindings: () => keybindings.value,
  enabled: () => toggles.value.vim_keys,
})

function handleOpenReview(item: PRRef) {
  void turnPage(false, item, () => {
    selectedPRItem.value = item
    reviewNavMeta.value = { ...item }
    currentPage.value = 'review'
  })
}

function handleOpenLocal(path: string) {
  void turnPage(false, null, () => {
    localPath.value = path
    currentPage.value = 'local'
  })
}

const lastLocalDir = useLocalStorage('gitura.lastLocalDir', '')

async function pickLocalRepo() {
  try {
    const path = await (await desktop()).OpenFolderPicker('Select a local repository', lastLocalDir.value)
    if (!path) return
    lastLocalDir.value = path
    handleOpenLocal(path)
  } catch (err) {
    toast.error('Could not open folder picker: ' + errorMessage(err))
  }
}

async function importTour() {
  if (serverBuild()) return pickTourFile()
  try {
    const id = await (await desktop()).ImportGuideFile()
    if (id) openGuide(id)
  } catch (err) {
    toast.error('Could not open the tour: ' + errorMessage(err))
  }
}

// Opened from the click itself: a browser only shows a file picker during a user gesture.
function pickTourFile() {
  const input = document.createElement('input')
  input.type = 'file'
  input.accept = '.json,application/json'
  input.onchange = async () => {
    const file = input.files?.[0]
    if (!file) return
    try {
      openGuide(await ImportGuide(await file.text()))
    } catch (err) {
      toast.error('Could not open the tour: ' + errorMessage(err))
    }
  }
  input.click()
}

function quit() {
  void wails().then((w) => w.Application.Quit())
}

function handleCloseReview() {
  void turnPage(true, reviewNavMeta.value, () => {
    currentPage.value = 'prList'
    selectedPRItem.value = null
    reviewNavMeta.value = null
  })
}

function handleUpdatePRMeta(meta: PRRef) {
  reviewNavMeta.value = meta
  prUpdates.set(prKey(meta), meta)
}

function openPRInBrowser() {
  const url = navMeta.value?.html_url
  if (!url) return
  openExternal(url)
}

// Links in rendered comments would otherwise navigate the app window itself away.
function openExternalLink(event: MouseEvent): void {
  const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href]') : null
  if (!link || event.defaultPrevented) return
  const url = new URL(link.href, location.href)
  if (url.origin === location.origin || !/^(https?|mailto):$/.test(url.protocol)) return
  event.preventDefault()
  openExternal(url.href)
}
useEventListener(document, 'click', openExternalLink)
useEventListener(document, 'auxclick', openExternalLink)

/** `svg` is a mermaid diagram, shown inline because an SVG drawn through <img> cannot load the images it links to. */
const zoomedImage = ref<{ src?: string; svg?: string; alt: string; origin: string } | null>(null)
// Separate from zoomedImage so the image stays rendered through the dialog's close animation.
const zoomOpen = ref(false)
// Linked images (badges, preview buttons) keep their link behaviour.
useEventListener(document, 'click', (event: MouseEvent) => {
  const target = event.target instanceof Element ? event.target : null
  const img = target?.closest<HTMLImageElement>('.markdown-body img')
  const diagram = target?.closest<SVGSVGElement>('.markdown-body .mermaid > svg')
  if (img && !img.closest('a[href]')) zoom(img, { src: img.currentSrc || img.src, alt: img.alt })
  else if (diagram && !diagram.closest('a[href]')) zoom(diagram, { svg: fullSizeDiagram(diagram), alt: 'Diagram' })
})

function zoom(from: Element, image: { src?: string; svg?: string; alt: string }): void {
  const box = from.getBoundingClientRect()
  // The dialog is centred in the window, so this origin makes it grow from the image that was clicked.
  const origin = `calc(50% + ${box.x + box.width / 2 - innerWidth / 2}px) calc(50% + ${box.y + box.height / 2 - innerHeight / 2}px)`
  zoomedImage.value = { ...image, origin }
  zoomOpen.value = true
}

/** The diagram's markup at its natural size; in the markdown body it is scaled down to the column. */
function fullSizeDiagram(svg: SVGSVGElement): string {
  const copy = svg.cloneNode(true) as SVGSVGElement
  const { width, height } = svg.viewBox.baseVal
  copy.setAttribute('width', String(width))
  copy.setAttribute('height', String(height))
  copy.style.maxWidth = ''
  return copy.outerHTML
}
</script>

<!-- Unscoped: view-transition pseudo-elements hang off <html>. Every rule is scoped to the transition's name in html[data-vt]. -->
<style>
/* page: the old page scales through and the new one springs forward (the other way round going back),
   while the pull request title flies between its list row and the title strip. Nothing can be clicked
   until the last of these animations ends, so the way back to the list is the shorter one. */
html[data-vt='page'] [data-vt-page] {
  view-transition-name: vt-page;
}
html[data-vt='page'] [data-vt-title] {
  view-transition-name: vt-title;
}
html[data-vt='page']::view-transition-group(vt-page) {
  overflow: clip;
}
html[data-vt='page']::view-transition-old(vt-page) {
  mix-blend-mode: normal;
  animation: vt-through var(--transition-duration-base) var(--ease-out) both;
}
html[data-vt='page']::view-transition-new(vt-page) {
  mix-blend-mode: normal;
  animation: vt-forward var(--transition-duration-show) var(--ease-spring) both;
}
html[data-vt='page'][data-vt-back]::view-transition-old(vt-page) {
  animation-name: vt-recede;
}
html[data-vt='page'][data-vt-back]::view-transition-new(vt-page) {
  animation-name: vt-return;
  animation-duration: var(--transition-duration-slower);
}
html[data-vt='page']::view-transition-group(vt-title) {
  z-index: 1;
  animation-duration: var(--transition-duration-slower);
  animation-timing-function: var(--ease-out);
}
html[data-vt='page']::view-transition-image-pair(vt-title) {
  animation: vt-lift var(--transition-duration-slower) var(--ease-out);
}
/* Each end keeps its own size instead of being stretched to the other's box. */
html[data-vt='page']::view-transition-old(vt-title),
html[data-vt='page']::view-transition-new(vt-title) {
  height: 100%;
  object-fit: none;
  object-position: left center;
  animation-duration: var(--transition-duration-slower);
}
@keyframes vt-through {
  to {
    opacity: 0;
    scale: 1.12;
  }
}
@keyframes vt-forward {
  from {
    opacity: 0;
    scale: 0.86;
    translate: 0 2rem;
  }
}
@keyframes vt-recede {
  to {
    opacity: 0;
    scale: 0.86;
  }
}
@keyframes vt-return {
  from {
    opacity: 0;
    scale: 1.12;
  }
}
@keyframes vt-lift {
  50% {
    scale: 1.12;
    filter: drop-shadow(0 0 0.5rem var(--color-wow-1));
  }
}

/* signin: the app is revealed through a circle growing out of the sign-in card; AuthPage sets --vt-x, --vt-y and --vt-r. */
html[data-vt='signin'] .vt-rim {
  view-transition-name: vt-rim;
}
html[data-vt='signin']::view-transition-old(root) {
  animation: vt-recede var(--transition-duration-show) var(--ease-out) both;
}
html[data-vt='signin']::view-transition-new(root) {
  mix-blend-mode: normal;
  animation: vt-reveal var(--transition-duration-show) var(--ease-out) both;
}
html[data-vt='signin']::view-transition-new(vt-rim) {
  animation:
    vt-rim-grow var(--transition-duration-show) var(--ease-out) both,
    vt-rim-fade var(--transition-duration-show) ease-in both;
}
@keyframes vt-reveal {
  from {
    clip-path: circle(0 at var(--vt-x, 50%) var(--vt-y, 50%));
  }
  to {
    clip-path: circle(var(--vt-r, 150vmax) at var(--vt-x, 50%) var(--vt-y, 50%));
  }
}
@keyframes vt-rim-grow {
  from {
    scale: 0;
  }
  to {
    scale: 4;
  }
}
@keyframes vt-rim-fade {
  to {
    opacity: 0;
  }
}
</style>
