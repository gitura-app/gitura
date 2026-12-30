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
      :fallback="!authState.is_authenticated ? 'gitura' : currentPage === 'guide' ? guideTitle : currentPage === 'guides' ? 'Guided reviews' : currentPage === 'grill' ? grillTitle : currentPage === 'grills' ? 'Design grills' : currentPage === 'inbox' ? 'Inbox' : !focused ? 'Pull requests' : 'gitura'"
      :local-label="authState.is_authenticated && currentPage === 'local' ? localLabel : undefined"
      :focused="focused !== false"
      :back-label="currentPage === 'guide' ? 'Back to guided reviews' : currentPage === 'grill' ? 'Back to design grills' : undefined"
      @open-pr="openPRInBrowser"
      @open-review="handleOpenReview"
      @back="goBack"
    />

    <!-- Page routing: every page sits in the one grid cell, so the leaving page keeps its box while it fades out over the entering one. -->
    <main class="relative grid flex-1 grid-cols-1 grid-rows-1 overflow-hidden" data-vt-page>
      <!-- :css is off while a view transition makes the change, or the page would animate twice. -->
      <Transition
        :css="!morphing"
        :enter-active-class="pageMotion.enter"
        :leave-active-class="pageMotion.leave"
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
            ref="reviewPage"
            :key="prKey(selectedPRItem)"
            :class="cell"
            :pr-item="selectedPRItem"
            :tab="openTab"
            @update-pr-meta="handleUpdatePRMeta"
            @open-review="handleOpenReview"
            @close-review="focused ? quit() : handleCloseReview()"
          />
          <LocalReviewPage v-else-if="page === 'local'" ref="localPage" :key="localPath" :class="cell" :path="localPath" />
          <GuideListPage v-else-if="page === 'guides' && focused === false" :class="cell" @open="openGuide" />
          <GuidePage
            v-else-if="page === 'guide' && guideId"
            ref="guidePage"
            :key="guideId"
            :class="cell"
            :guide-id="guideId"
            @close="openGuides()"
            @open-review="handleOpenReview"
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
      <DialogContent class="flex h-[min(34rem,85vh)] gap-0 overflow-hidden p-0 border border-border sm:max-w-3xl *:data-[slot=dialog-close]:top-3 max-md:h-dvh max-md:w-full max-md:max-w-none max-md:rounded-none max-md:border-0" :aria-describedby="undefined">
        <SettingsPage />
      </DialogContent>
    </Dialog>


    <PRSearchDialog v-if="railLayout && focused === false" v-model:open="searchOpen" :current="reviewNavMeta" @open-review="openFromSearch" />

    <ImageZoom />
    <UnsentCommentsDialog ref="unsentDialog" />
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
import { computed, ref, reactive, onMounted, watch } from 'vue'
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
import { ImportGuide } from '@/api/guide'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { useAuth } from '@/composables/useAuth'
import { buildAvatarProxyURL } from '@/lib/avatar'
import type { PRRef } from '@/types/pr'
import { onEvent } from '@/lib/platform/events'
import { wails } from '@/lib/platform/desktop'
import { openExternal } from '@/lib/platform/openExternal'
import { serverBuild } from '@/lib/platform/serverBuild'
import { dropForeignPushSubscription, turnOffPushHere } from '@/composables/usePush'
import SideRail from '@/components/shell/SideRail.vue'
import BottomNav from '@/components/shell/BottomNav.vue'
import TitleStrip from '@/components/shell/TitleStrip.vue'
import UnsentCommentsDialog from '@/components/shell/UnsentCommentsDialog.vue'
import ImageZoom from '@/components/shell/ImageZoom.vue'
import { morphing } from '@/components/shell/morph'
import '@/components/shell/viewTransitions.css'
import PRSearchDialog from '@/components/pr/PRSearchDialog.vue'
import { myOpenPRs } from '@/lib/pr/prQuery'
import { prKey, prMapKey, samePR } from '@/lib/pr/prKey'
import { prParam } from '@/lib/pr/prParam'
import { clearIgnoredPRs } from '@/composables/useIgnoredPRs'
import { forgetProposalEdits } from '@/composables/useProposals'
import { forgetReplyDrafts } from '@/components/comment/ReplyComposer.vue'
import { keyLabel, useKeybindings } from '@/composables/useKeybindings'
import { useShortcuts } from '@/composables/useShortcuts'
import { useVimKeys } from '@/composables/useVimKeys'
import { useReviewTabs, type ReviewTab } from '@/composables/useReviewTabs'
import { useMobile } from '@/composables/useMobile'
import { useAgentActivity } from '@/composables/useAgentActivity'
import { useNotices } from '@/composables/useNotices'
import { usePageMotion, type AppPage } from '@/composables/usePageMotion'

const { authState, refreshAuthState, logout } = useAuth()
const mobile = useMobile()
const currentPage = ref<AppPage>('prList')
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
const cell = 'col-start-1 row-start-1 min-h-0 min-w-0'
const { pageMotion, pageScroll, morphPage } = usePageMotion(page)

const guidePage = ref<InstanceType<typeof GuidePage> | null>(null)
const reviewPage = ref<InstanceType<typeof PRReviewPage> | null>(null)
const localPage = ref<InstanceType<typeof LocalReviewPage> | null>(null)
const unsentDialog = ref<InstanceType<typeof UnsentCommentsDialog> | null>(null)

/**
 * Changes the page as the view transition `page`; `pr` is the pull request whose title flies between its row and the
 * title strip. Leaving a review first asks about the comments it would drop.
 */
async function turnPage(back: boolean, pr: PRRef | null, change: () => void) {
  if (currentPage.value === 'guide' && guidePage.value) return guidePage.value.leave(() => void morphPage(back, pr, change))
  const open = currentPage.value === 'review' ? reviewPage.value : currentPage.value === 'local' ? localPage.value : null
  if (open) return unsentDialog.value?.guard(open, () => void morphPage(back, pr, change))
  return morphPage(back, pr, change)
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

const { inboxCount, hasGrills, hasGuides } = useAgentActivity(focused, currentPage, { guide: openGuide, grill: openGrill })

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
  if (!serverBuild()) return
  // Left in the address: a program embedding the page reloads it and expects the same pull request back.
  const pr = prParam(location.search)
  if (pr) handleOpenReview(pr)
  else openNoticeParam()
})

const { openNoticeParam } = useNotices({ inbox: openInbox, guide: openGuide, grill: openGrill, proposals: openProposals })

// Opens what the command line asked for (`gitura 123`, `gitura my-branch`, `gitura --local`) once signed in.
async function openLaunch() {
  if (serverBuild() || !authState.value.is_authenticated) return
  try {
    const launch = await (await desktop()).TakeLaunch()
    const pr = launch?.pr
    if (pr) (launch.proposals ? openProposals : handleOpenReview)({ owner: pr.owner, repo: pr.repo, number: pr.number, title: pr.title, state: pr.state, is_draft: pr.is_draft, html_url: pr.html_url })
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

// Another account must not find, and send, what the one before it was writing. The same one gets it back.
let writer = ''
watch(() => authState.value.login, (login) => {
  if (!login) return
  if (writer && writer !== login) {
    forgetReplyDrafts()
    forgetProposalEdits()
  }
  writer = login
}, { immediate: true })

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

function openFromSearch(item: PRRef) {
  if (currentPage.value === 'review' && reviewNavMeta.value && samePR(reviewNavMeta.value, item)) return
  handleOpenReview(item)
}

useShortcuts({ quickOpen: () => { searchOpen.value = true } }, { active: () => railLayout.value && focused.value === false, overDialogs: true })

const { reviewTab } = useReviewTabs()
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
})

// The review view a pull request opens on.
const openTab = ref<ReviewTab>('overview')

function handleOpenReview(item: PRRef, tab: ReviewTab = 'overview') {
  // Already open: the page stays, and its comments with it.
  const stays = currentPage.value === 'review' && !!selectedPRItem.value && samePR(selectedPRItem.value, item)
  void (stays ? morphPage : turnPage)(false, item, () => {
    openTab.value = tab
    selectedPRItem.value = item
    reviewNavMeta.value = { ...item }
    currentPage.value = 'review'
  })
}

/** Opens the pull request agents proposed replies on, at its threads; one on screen only changes its view. */
function openProposals(pr: PRRef) {
  if (currentPage.value === 'review' && selectedPRItem.value && samePR(selectedPRItem.value, pr)) reviewTab.value = 'conversation'
  else handleOpenReview(pr, 'conversation')
}

function handleOpenLocal(path: string) {
  const stays = currentPage.value === 'local' && localPath.value === path
  void (stays ? morphPage : turnPage)(false, null, () => {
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
  prUpdates.set(prMapKey(meta), meta)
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
</script>
