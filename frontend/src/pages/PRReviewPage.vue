<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { serverBuild } from '@/lib/platform/serverBuild'
import { nextTick, onMounted, reactive, ref, computed, watch, watchEffect, provide } from 'vue'
import { RefreshCw, ChevronLeft, ChevronRight, FolderOpen, ChevronDown, GitMerge, TriangleAlert } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import CommentSummaryList from '@/components/comment/CommentSummaryList.vue'
import CommentDetailPanel from '@/components/comment/CommentDetailPanel.vue'
import RunPanel from '@/components/run/RunPanel.vue'
import RunHistoryButton from '@/components/run/RunHistoryButton.vue'
import DiffReviewView from '@/components/diff/DiffReviewView.vue'
import PROverviewPanel from '@/components/pr/PROverviewPanel.vue'
import { PageState, PageToolbar, SegmentedSwitch, ShortcutHint, SidePane, TitleActions } from '@/components/layout'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import CountUp from '@/components/motion/CountUp.vue'
import { confetti } from '@/components/motion/wow'
import { collapse, collapseX, collapsible, collapsibleX } from '@/components/motion/motion'
import { useCommentThreads } from '@/composables/useCommentThreads'
import { provideReviewTarget } from '@/composables/useReviewTarget'
import { useLivePR } from '@/composables/useLivePR'
import { PROPOSAL_POSTED, useProposals } from '@/composables/useProposals'
import StrayReplies from '@/components/comment/StrayReplies.vue'
import { useAuth } from '@/composables/useAuth'
import type { PRId, PRRef } from '@/types/pr'
import type * as model from '@/types/model'
import { useToggles } from '@/composables/useToggles'
import { commands as sharedCommands, loadCommands } from '@/composables/useCommands'
import { desktop } from '@/lib/platform/desktop'
import { openExternal } from '@/lib/platform/openExternal'
import { GetPROverview, GetPRTimeline, MergePR, ClosePR } from '@/api/pr'
import { toast } from 'vue-sonner'
import { useReviewTabs, type ReviewTab } from '@/composables/useReviewTabs'
import { useRefreshKey } from '@/composables/useRefreshKey'
import { useShortcuts } from '@/composables/useShortcuts'
import { useKeybindings, keyLabel } from '@/composables/useKeybindings'
import { useEventListener } from '@vueuse/core'
import { usePaneBack } from '@/composables/useMobile'
import type { UnsentComments } from '@/lib/diff/diffLayout'

const { reviewTab, tabBadges, proposalCount, overviewMode } = useReviewTabs()
// A tab slides in from the side its button sits on, and the one it replaces drops back. The Files tab can hold a diff
// of thousands of lines, so going to or from it only the arriving panel moves and the other is gone at once.
const TAB_ORDER: ReviewTab[] = ['overview', 'conversation', 'files']
const tabMotion = ref('tab-next')
watch(reviewTab, (to, from) => {
  const side = TAB_ORDER.indexOf(to) > TAB_ORDER.indexOf(from) ? 'next' : 'prev'
  tabMotion.value = to === 'files' || from === 'files' ? `tab-lite-${side}` : `tab-${side}`
}, { flush: 'sync' })

const props = withDefaults(defineProps<{
  prItem: PRRef
  /** The view it opens on; Overview unless set. */
  tab?: ReviewTab
  /** Set by a guided review: the review opens on Files at these files and lines. */
  focus?: model.GuideFocus[]
  /**
   * False while a guided review keeps this page mounted but hidden: its title-strip controls and shortcuts are off, and
   * the controls mount again with the strip's targets when it shows.
   */
  shown?: boolean
  /** Set by a guided review: the element its Files toolbar moves into. */
  toolbarTarget?: string
}>(), { shown: true })
const shown = computed(() => props.shown !== false)

const emit = defineEmits<{
  (e: 'close-review'): void
  (e: 'update-pr-meta', meta: PRRef): void
  (e: 'sent', token: symbol, drafts: model.DraftCommentDTO[]): void
  (e: 'submitting', token: symbol): void
  (e: 'draft-adding', token: symbol): void
  (e: 'draft-added', token: symbol, draft: model.DraftCommentDTO): void
  (e: 'draft-edited', from: model.DraftCommentDTO, to: model.DraftCommentDTO): void
}>()

// Read once: the page is keyed by its PR, and a call in flight when it closes must stay on that PR.
const pr: PRId = { owner: props.prItem.owner, repo: props.prItem.repo, number: props.prItem.number }
provideReviewTarget(pr)

reviewTab.value = props.focus?.length ? 'files' : props.tab ?? 'overview'

// ── Commands ────────────────────────────────────────────────────────────────
const commands = computed(() => sharedCommands.value ?? [])

// ── Run panel ──────────────────────────────────────────────────────────────
const runPanelOpen = ref(false)

// ── DiffReviewView bridge ──────────────────────────────────────────────────
const diffReviewRef = ref<InstanceType<typeof DiffReviewView> | null>(null)
const { toggles } = useToggles()
const showDiffThreads = ref(toggles.value.show_comments)

const refreshing = ref(false)
const OUTDATED = { commits: 'New commits.', details: 'This pull request changed.' }
const overview = ref<model.PROverviewDTO | null>(null)
const showResolvedReviews = ref(toggles.value.show_resolved_reviews)
const THREAD_FILTERS = [{ value: false, label: 'Unresolved' }, { value: true, label: 'All' }]

// ── Proposed replies ───────────────────────────────────────────────────────
const { proposals } = useProposals(pr)
const proposed = computed(() => new Set(proposals.value.map((p) => p.thread_id)))

const {
  threads,
  prSummary,
  loading,
  error,
  showResolved,
  loadProgress,
  currentIndex,
  queue,
  openThreads,
  currentThread,
  canGoForward,
  canGoBack,
  loadPR,
  toggleShowResolved,
  goNext,
  goPrev,
  resolveThread,
  unresolveThread,
  markResolved,
  addReplyToThread,
  reloadReviewActivity,
} = useCommentThreads(pr, (rootId) => proposed.value.has(rootId))

const { outdated, state: prState, isDraft, conflicted, checks, loadWith } = useLivePR(pr, () => shown.value, prSummary, syncConversation)

const { authState } = useAuth()
provide('viewerLogin', computed(() => authState.value.login))
const isOwnPR = computed(() => !!prSummary.value?.author_login && prSummary.value.author_login === authState.value.login)

// A phone shows the thread list or one thread, never both.
const threadOpen = ref(false)
usePaneBack(() => shown.value && reviewTab.value === 'conversation' && threadOpen.value, 'Back to threads', () => (threadOpen.value = false), 'conversation')

function handleSelect(index: number): void {
  currentIndex.value = index
  threadOpen.value = true
}

const { bindings } = useKeybindings()
const detailPanel = ref<InstanceType<typeof CommentDetailPanel> | null>(null)
function jumpComment(dir: 1 | -1): void {
  if (!detailPanel.value?.jumpComment(dir)) void (dir > 0 ? goNext() : goPrev())
}
useShortcuts({
  nextThread: goNext,
  prevThread: goPrev,
  nextComment: () => jumpComment(1),
  prevComment: () => jumpComment(-1),
  reply: async () => {
    if (!currentThread.value) return
    threadOpen.value = true
    await nextTick()
    detailPanel.value?.focusReply()
  },
  // Resolving opens the next thread, so a held key would resolve them all.
  toggleResolved: (event) => { if (!event.repeat) detailPanel.value?.toggleResolved() },
}, { active: () => shown.value && reviewTab.value === 'conversation' })

watchEffect(() => {
  tabBadges.overview = overview.value?.reviews.filter((r) => r.has_threads && !r.all_threads_resolved).length ?? 0
  tabBadges.conversation = threads.value.filter((t) => !t.resolved).length
  proposalCount.value = proposals.value.length
})

const unsentComments: UnsentComments = reactive(new Map())

function handleReplySent(comment: model.ReviewCommentDTO): void {
  void addReplyToThread(comment)
}
function handleSuggestionCommitted(): void {}

const runIn = ref<HTMLElement | null>(null)
const runInFlash = ref(0)

async function handleRan(): Promise<void> {
  runPanelOpen.value = true
  if (localPath.value) return
  // With no path the command runs in gitura's own working directory, so point at where to set it.
  runInFlash.value++
  await nextTick()
  runIn.value?.querySelector('button')?.focus()
}

/** Reads the reviews and comments again. The description stays as the user reads it: only loading the PR changes it. */
async function readOverview(): Promise<void> {
  const next = await GetPROverview(pr, showResolvedReviews.value)
  overview.value = { ...next, summary: overview.value?.summary ?? next.summary }
}

async function refreshOverview(): Promise<void> {
  try {
    await readOverview()
  } catch (err) {
    toast.error('Could not load overview: ' + errorMessage(err))
  }
}

const resolvingId = ref<number | null>(null)
const conversationPane = ref<HTMLElement | null>(null)
const unresolvedCount = computed(() => threads.value.filter((t) => !t.resolved).length)

async function handleResolve(rootId: number): Promise<void> {
  // Set for the one render in which the row leaves the list: resolveThread marks the thread before its first await.
  resolvingId.value = rootId
  await resolveThread(rootId)
  resolvingId.value = null
  if (unresolvedCount.value === 0) confetti(reviewTab.value === 'conversation' ? conversationPane.value : null)
  await refreshOverview()
}

async function handleUnresolve(rootId: number): Promise<void> {
  await unresolveThread(rootId)
  await refreshOverview()
}

async function handleReviewActivity(): Promise<void> {
  await reloadReviewActivity()
  await refreshOverview()
}

provide('commentDeleted', handleReviewActivity)

/** Brings in what others wrote, without a word when it fails: the next change on GitHub tries again. */
async function syncConversation(): Promise<boolean> {
  if (!(await reloadReviewActivity(true))) return false
  try {
    await readOverview()
    return true
  } catch {
    return false
  }
}

provide(PROPOSAL_POSTED, ({ proposal, warning }) => {
  const id = Number(/#discussion_r(\d+)$/.exec(proposal.url ?? '')?.[1])
  if (id) {
    void addReplyToThread({
      id, in_reply_to_id: proposal.thread_id, review_id: 0, body: proposal.body, diff_hunk: '', is_suggestion: false,
      author_login: authState.value.login, author_avatar: authState.value.avatar_url, created_at: proposal.updated_at, html_url: proposal.url,
    })
  }
  if (warning) {
    toast.warning(warning)
  } else if (proposal.resolve) {
    resolvingId.value = proposal.thread_id
    markResolved(proposal.thread_id)
    void nextTick(() => { resolvingId.value = null })
    if (unresolvedCount.value === 0) confetti(reviewTab.value === 'conversation' ? conversationPane.value : null)
  }
  // The server a desktop follows may have posted it, so the PR's own route is asked rather than trusted to know.
  void syncConversation()
})

const load = () => loadWith(loadPR)

async function refreshPRView(): Promise<void> {
  refreshing.value = true
  try {
    if (await load()) await diffReviewRef.value?.reload()
  } catch (err) {
    toast.error('Could not refresh PR data: ' + errorMessage(err))
  } finally {
    refreshing.value = false
  }
}
useRefreshKey(() => { if (!loading.value && !refreshing.value) return refreshPRView() }, () => shown.value)

// ── Merge / close ─────────────────────────────────────────────────────────
type PRAction = 'merge' | 'squash' | 'rebase' | 'close'
const prActionLabels: Record<PRAction, string> = { merge: 'Merge', squash: 'Squash and merge', rebase: 'Rebase and merge', close: 'Close pull request' }
const confirmingAction = ref<PRAction | null>(null)
// Separate from confirmingAction so the dialog keeps its text while it animates out.
const confirmOpen = ref(false)
// The head on screen when the merge was asked for: a refresh behind the dialog can bring one the user hasn't seen.
let askedHead = ''
const actionRunning = ref(false)
const actionError = ref('')
const actionFailures = ref(0)
const mergeButton = ref<HTMLElement | null>(null)
const mergedStamp = ref(false)
// Longer than the merged-stamp animation below, which ends invisible: a busy reload can start it late.
const STAMP_MS = 2600

const prOpen = computed(() => (prState.value ?? props.prItem.state ?? 'open') === 'open')
const mergeMenuOpen = ref(false)
useShortcuts({ merge: () => { mergeMenuOpen.value = true } }, { active: () => shown.value && prOpen.value })

function askAction(action: PRAction): void {
  actionError.value = ''
  confirmingAction.value = action
  askedHead = prSummary.value?.head_sha ?? ''
  confirmOpen.value = true
}

async function runAction(): Promise<void> {
  const action = confirmingAction.value
  if (!action) return
  actionRunning.value = true
  try {
    await (action === 'close' ? ClosePR(pr) : MergePR(pr, action, askedHead))
    confirmOpen.value = false
    if (action !== 'close') {
      confetti(mergeButton.value, 160)
      mergedStamp.value = true
      setTimeout(() => { mergedStamp.value = false }, STAMP_MS)
    }
    toast.success(action === 'close' ? 'Pull request closed' : 'Pull request merged')
    await refreshPRView()
    if (action !== 'close' && toggles.value.return_after_merge) emit('close-review')
  } catch (err) {
    actionError.value = errorMessage(err)
    actionFailures.value++
  } finally {
    actionRunning.value = false
  }
}

// ── Per-PR local path ─────────────────────────────────────────────────────
const localPath = ref('')
// Commands, and the checkout they run in, are the desktop's: the server build runs nothing for a user.
const onDesktop = !serverBuild()

async function loadLocalPath(): Promise<void> {
  if (!onDesktop) return
  try {
    localPath.value = await (await desktop()).GetPRLocalPath(props.prItem.owner, props.prItem.repo, props.prItem.number)
  } catch {
    // Non-fatal: path simply stays empty
  }
}

async function saveLocalPath(path: string): Promise<void> {
  localPath.value = path
  try {
    await (await desktop()).SetPRLocalPath(props.prItem.owner, props.prItem.repo, props.prItem.number, path)
  } catch {
    // Non-fatal: value was set in-memory but not persisted
  }
}

async function browseForPath(): Promise<void> {
  try {
    const selected = await (await desktop()).OpenFolderPicker(
      'Select local repository folder',
      localPath.value || '',
    )
    if (selected) {
      await saveLocalPath(selected)
    }
  } catch (err) {
    toast.error('Could not open folder picker: ' + errorMessage(err))
  }
}

onMounted(() => {
  // After the PR loads, so a found clone can prefer the worktree on its head branch.
  void loadPR().then(loadLocalPath)
  void loadCommands()
})

watch(showResolvedReviews, async () => {
  if (loading.value || !prSummary.value) return
  try {
    await readOverview()
  } catch (err) {
    toast.error('Could not update overview: ' + errorMessage(err))
  }
})

watch(prSummary, async (summary) => {
  if (!summary) return
  try {
    overview.value = await GetPROverview(pr, showResolvedReviews.value)
  } catch (err) {
    toast.error('Could not load overview: ' + errorMessage(err))
  }
})

defineExpose({
  showFocus: (f: model.GuideFocus) => {
    reviewTab.value = 'files'
    return diffReviewRef.value?.showFocus(f) ?? Promise.resolve(false)
  },
  clearFocus: () => {
    reviewTab.value = 'overview'
    diffReviewRef.value?.clearFocus()
  },
  unsentCount: () => diffReviewRef.value?.unsentCount() ?? [...unsentComments.values()].filter((c) => !c.sending).length,
  draftsSettled: () => diffReviewRef.value?.draftsSettled() ?? Promise.resolve(),
  /** The PR head of the diff on screen; '' while unknown. */
  renderedHead: computed(() => diffReviewRef.value?.renderedHead ?? ''),
  /** The PR or its diff failed to load, so the head stays unknown until a refresh. */
  loadFailed: computed(() => !!error.value || !!diffReviewRef.value?.loadFailed),
})

// Fetched once the timeline is first shown, then kept in step with the overview, which every review activity refreshes.
const timeline = ref<model.PRTimelineDTO | null>(null)
watch([() => reviewTab.value === 'overview' && overviewMode.value === 'timeline', overview], async ([open], [, before]) => {
  if (!open || !overview.value || (timeline.value && overview.value === before)) return
  try {
    timeline.value = await GetPRTimeline(pr)
  } catch (err) {
    toast.error('Could not load timeline: ' + errorMessage(err))
  }
})
// A refresh reloads the PR, which refetches its commits.
watch(prSummary, () => { timeline.value = null })

watch(
  [prSummary, prState, isDraft, checks],
  ([summary, state, draft, prChecks]) => {
    emit('update-pr-meta', {
      owner: props.prItem.owner,
      repo: props.prItem.repo,
      number: props.prItem.number,
      title: summary?.title ?? props.prItem.title,
      state: state ?? props.prItem.state,
      is_draft: draft ?? props.prItem.is_draft,
      html_url: summary?.html_url ?? props.prItem.html_url,
      checks: prChecks,
    })
  },
  { immediate: true },
)
</script>

<template>
  <div class="relative flex flex-col h-full">
    <p role="status" class="sr-only">{{ shown && outdated ? OUTDATED[outdated] : '' }}</p>
    <!-- Refresh affects the whole PR, so it lives in the title strip. -->
    <TitleActions v-if="shown" pr>
      <!-- With news on GitHub it says so; the diff under the reader changes only when they press it. -->
      <Button
        variant="ghost"
        size="xs"
        class="min-w-7 gap-0 border px-1.5! max-md:min-w-9"
        :class="outdated
          ? 'border-info/40 bg-info-bg/15 text-info hover:bg-info-bg/25 hover:text-info'
          : 'border-transparent text-muted-foreground hover:text-foreground'"
        :disabled="loading || refreshing"
        :aria-label="refreshing ? 'Refreshing pull request' : outdated ? undefined : 'Refresh pull request'"
        :title="refreshing ? 'Refreshing…' : 'Refresh pull request'"
        @click="refreshPRView()"
      >
        <RefreshCw :class="['h-3.5 w-3.5', (loading || refreshing) && 'animate-spin']" />
        <Transition v-bind="collapseX('ml-0!')">
          <span v-if="outdated" class="ml-1.5" :class="collapsibleX">
            <span class="min-w-0"><span class="mr-1 max-md:sr-only">{{ OUTDATED[outdated] }}</span>Refresh</span>
          </span>
        </Transition>
      </Button>
    </TitleActions>
    <TitleActions v-if="shown">
      <RunHistoryButton v-if="onDesktop" v-model:open="runPanelOpen" />
      <!-- In the strip from the start, not once the PR has loaded: the list only holds open PRs, so an unknown state counts
           as open. It closes up once the PR is merged or closed. -->
      <Transition v-bind="collapseX('-ml-0.5!')">
        <span v-if="prOpen" class="ml-1" :class="collapsibleX">
          <span ref="mergeButton" class="min-w-0">
            <DropdownMenu v-model:open="mergeMenuOpen">
              <DropdownMenuTrigger as-child>
                <Button
                  variant="outline"
                  size="xs"
                  :class="['gap-1.5 px-2.5', conflicted
                    ? 'border-warning/40 bg-warning/15 text-warning hover:bg-warning/25 hover:text-warning'
                    : 'border-success/40 bg-success/15 text-success hover:bg-success/25 hover:text-success']"
                  :aria-label="conflicted ? 'Merge conflicts: resolve or close pull request' : 'Merge or close pull request'"
                  :aria-keyshortcuts="bindings.merge.replace('Ctrl', 'Control') || undefined"
                  :title="conflicted
                    ? `This branch has conflicts with ${prSummary?.base_branch}. Resolve them before you merge.`
                    : bindings.merge ? `Merge or close pull request (${keyLabel(bindings.merge)})` : 'Merge or close pull request'"
                >
                  <component :is="conflicted ? TriangleAlert : GitMerge" class="h-3.5 w-3.5" />
                  <span class="max-md:sr-only">{{ conflicted ? 'Conflicts' : 'Merge' }}</span>
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem :disabled="!prSummary || isDraft || conflicted" @select="askAction('merge')">{{ prActionLabels.merge }}</DropdownMenuItem>
                <DropdownMenuItem :disabled="!prSummary || isDraft || conflicted" @select="askAction('squash')">{{ prActionLabels.squash }}</DropdownMenuItem>
                <DropdownMenuItem :disabled="!prSummary || isDraft || conflicted" @select="askAction('rebase')">{{ prActionLabels.rebase }}</DropdownMenuItem>
                <DropdownMenuItem v-if="conflicted" @select="openExternal(`${prSummary!.html_url}/conflicts`)">Resolve on GitHub</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" :disabled="!prSummary" @select="askAction('close')">{{ prActionLabels.close }}</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </span>
        </span>
      </Transition>
    </TitleActions>

    <Dialog :open="confirmOpen" @update:open="(open: boolean) => { if (!open && !actionRunning) confirmOpen = false }">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>{{ confirmingAction && prActionLabels[confirmingAction] }}?</DialogTitle>
        </DialogHeader>
        <div>
          <p class="text-sm text-muted-foreground">
            {{ confirmingAction === 'close'
              ? `Close #${prSummary?.number} without merging.`
              : `${confirmingAction && prActionLabels[confirmingAction]} ${prSummary?.head_branch} into ${prSummary?.base_branch}. Fails if new commits were pushed since this PR was loaded.` }}
          </p>
          <Transition v-bind="collapse">
            <div v-if="actionError" :class="collapsible">
              <div class="min-h-0"><p :key="actionFailures" class="pt-2 text-sm text-destructive wow-shake">{{ actionError }}</p></div>
            </div>
          </Transition>
        </div>
        <DialogFooter>
          <Button variant="ghost" :disabled="actionRunning" @click="confirmOpen = false">Cancel</Button>
          <Button :variant="confirmingAction === 'close' ? 'destructive' : 'default'" class="relative" :class="actionRunning && 'wow-glow'" :disabled="actionRunning" @click="runAction()">
            <BusyLabel :busy="actionRunning">{{ confirmingAction && prActionLabels[confirmingAction] }}</BusyLabel>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <!-- Loader, error and content share one cell, so the loader fades out over what replaces it. -->
    <div class="grid min-h-0 flex-1 grid-cols-1 grid-rows-1">
      <Transition leave-active-class="transition-opacity duration-fast pointer-events-none" leave-to-class="opacity-0">
        <!-- Clipped: a panel sliding in overshoots its place for a few frames. -->
        <div v-if="prSummary" class="grid min-h-0 min-w-0 grid-cols-1 grid-rows-1 overflow-hidden [grid-area:1/1]">
          <Transition :name="tabMotion">
            <div v-show="reviewTab === 'conversation'" class="flex min-h-0 min-w-0 overflow-hidden [grid-area:1/1]">
              <!-- Left: thread list with its own filter -->
              <SidePane :mobile-hidden="threadOpen">
                <template #header>
                  <span class="min-w-0 truncate text-xs font-medium">Threads</span>
                  <SegmentedSwitch
                    v-slot="{ option }"
                    :model-value="showResolved"
                    :options="THREAD_FILTERS"
                    class="ml-auto"
                    aria-label="Thread filter"
                    @update:model-value="toggleShowResolved()"
                  >{{ option.label }} <CountUp :value="option.value ? threads.length : openThreads.length" class="opacity-60" /></SegmentedSwitch>
                </template>
                <StrayReplies :threads="threads" :look-again="() => reloadReviewActivity(true)" />
                <div class="flex-1 min-h-0 overflow-y-auto">
                  <CommentSummaryList
                    :threads="queue"
                    :total="threads.length"
                    :review-numbers="overview?.review_numbers"
                    :current-index="currentIndex"
                    :show-resolved="showResolved"
                    :commands="commands"
                    :resolving-id="resolvingId"
                    :proposed="proposed"
                    @select="handleSelect"
                    @show-all="toggleShowResolved()"
                    @ran="handleRan"
                  />
                </div>
              </SidePane>

              <!-- Right: thread pager and detail -->
              <div ref="conversationPane" class="flex flex-col flex-1 min-w-0 min-h-0 overflow-hidden" :class="!threadOpen && 'max-md:hidden'">
                <!-- Stays when no thread is listed, so the detail below never jumps. -->
                <PageToolbar class="gap-1">
                  <span class="text-muted-foreground tabular-nums">
                    <template v-if="queue.length > 0">Thread {{ currentIndex + 1 }} of <CountUp :value="queue.length" /></template>
                    <template v-else>No threads</template>
                  </span>
                  <span class="flex-1" />
                  <span class="hidden lg:inline mr-2"><ShortcutHint :keys="[bindings.prevThread, bindings.nextThread]">to move,</ShortcutHint> <ShortcutHint :keys="[bindings.prevComment, bindings.nextComment]">through comments</ShortcutHint></span>
                  <span v-if="currentThread" class="hidden xl:inline mr-2"><ShortcutHint v-if="bindings.reply" :keys="bindings.reply">to reply,</ShortcutHint> <ShortcutHint v-if="bindings.toggleResolved" :keys="bindings.toggleResolved">to {{ currentThread.resolved ? 'unresolve' : 'resolve' }}</ShortcutHint></span>
                  <Button variant="ghost" size="xs" class="gap-1" :disabled="!canGoBack" @click="goPrev()">
                    <ChevronLeft class="h-3.5 w-3.5" /> Previous
                  </Button>
                  <Button variant="ghost" size="xs" class="gap-1" :disabled="!canGoForward" @click="goNext()">
                    Next <ChevronRight class="h-3.5 w-3.5" />
                  </Button>
                </PageToolbar>
                <CommentDetailPanel
                  ref="detailPanel"
                  data-vim-pane
                  :thread="currentThread"
                  :index="currentIndex"
                  :all-resolved="threads.length > 0 && unresolvedCount === 0"
                  :commands="commands"
                  class="flex-1 overflow-hidden"
                  @resolve="handleResolve"
                  @unresolve="handleUnresolve"
                  @reply-sent="handleReplySent"
                  @suggestion-committed="handleSuggestionCommitted"
                  @ran="handleRan"
                />
              </div>
            </div>
          </Transition>

          <Transition :name="tabMotion">
            <PROverviewPanel
              data-vim-pane
              v-show="reviewTab === 'overview'"
              v-model:show-resolved-reviews="showResolvedReviews"
              v-model:mode="overviewMode"
              :overview="overview"
              :timeline="timeline"
              :threads="threads"
              :checks="checks"
              class="min-h-0 min-w-0 [grid-area:1/1]"
              @ran="handleRan"
            />
          </Transition>

          <Transition :name="tabMotion">
            <DiffReviewView
              v-show="reviewTab === 'files'"
              ref="diffReviewRef"
              :threads="threads"
              v-model:show-threads="showDiffThreads"
              :is-own-pr="isOwnPR"
              :head-sha="prSummary?.head_sha ?? ''"
              :active="shown && reviewTab === 'files'"
              :unsent-comments="unsentComments"
              :toolbar-target="toolbarTarget"
              class="min-h-0 min-w-0 overflow-hidden [grid-area:1/1]"
              @resolve="handleResolve"
              @unresolve="handleUnresolve"
              @reply-sent="handleReplySent"
              @threads-changed="handleReviewActivity"
              @ran="handleRan"
              :focus="focus"
              @sent="(token, drafts) => emit('sent', token, drafts)"
              @submitting="(token) => emit('submitting', token)"
              @draft-adding="(token) => emit('draft-adding', token)"
              @draft-added="(token, d) => emit('draft-added', token, d)"
              @draft-edited="(from, to) => emit('draft-edited', from, to)"
            />
          </Transition>
        </div>

        <PageState v-else-if="error" class="[grid-area:1/1]" :error="error" :busy="loading" @retry="load()" />

        <PageState v-else class="[grid-area:1/1]" loading="Loading review…">
          <div class="text-xs tabular-nums" :class="{ invisible: loadProgress.loaded === 0 }">
            <CountUp :value="loadProgress.loaded" /> thread{{ loadProgress.loaded !== 1 ? 's' : '' }} loaded
            <span v-if="loadProgress.total > 0"> of {{ loadProgress.total }}</span>
          </div>
        </PageState>
      </Transition>
    </div>

    <template v-if="prSummary && onDesktop">
      <RunPanel
        :open="runPanelOpen"
        :current-thread-root-id="reviewTab === 'conversation' ? currentThread?.root_id : undefined"
        @close="runPanelOpen = false"
      >
        <template #run-in>
          <span ref="runIn" class="relative flex min-w-0">
            <span v-if="runInFlash" :key="runInFlash" aria-hidden="true" class="pointer-events-none absolute inset-0 rounded-md wow-ring" />
            <DropdownMenu>
              <DropdownMenuTrigger as-child>
                <Button variant="ghost" size="xs" class="min-w-0 shrink gap-1.5" aria-label="Local checkout for commands">
                  <FolderOpen class="h-3.5 w-3.5 shrink-0" />
                  <span class="text-muted-foreground shrink-0">Run in</span>
                  <span class="font-mono truncate" :class="!localPath && 'text-muted-foreground italic font-sans'">{{ localPath || 'not set' }}</span>
                  <ChevronDown class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" class="w-80 p-2">
                <div class="flex items-center gap-2">
                  <Input
                    :value="localPath"
                    placeholder="Local repo path..."
                    class="h-8 text-xs font-mono"
                    aria-label="Local repository path"
                    @change="(e: Event) => saveLocalPath((e.target as HTMLInputElement).value)"
                  />
                  <Button
                    variant="outline"
                    size="sm"
                    class="shrink-0"
                    aria-label="Browse for local repository folder"
                    @click="browseForPath()"
                  >
                    Browse
                  </Button>
                </div>
              </DropdownMenuContent>
            </DropdownMenu>
          </span>
        </template>
      </RunPanel>
    </template>

    <div v-if="mergedStamp" aria-hidden="true" class="pointer-events-none absolute inset-0 z-50 grid place-items-center wow-sheen">
      <div class="merged-stamp relative flex items-center gap-4 rounded-2xl border-4 border-wow-1 bg-background/80 px-10 py-5 text-5xl font-black tracking-widest text-wow-1 uppercase wow-ring">
        <GitMerge class="size-12" />
        Merged
      </div>
    </div>
  </div>
</template>

<style scoped>
.tab-next-enter-active,
.tab-prev-enter-active,
.tab-lite-next-enter-active,
.tab-lite-prev-enter-active {
  transition: opacity var(--transition-duration-base) var(--ease-out), transform var(--transition-duration-slower) var(--ease-spring);
}
.tab-next-enter-from {
  opacity: 0;
  transform: perspective(75rem) translateX(5rem) rotateY(-14deg) scale(0.94);
}
.tab-prev-enter-from {
  opacity: 0;
  transform: perspective(75rem) translateX(-5rem) rotateY(14deg) scale(0.94);
}
.tab-lite-next-enter-from {
  opacity: 0;
  transform: translateX(3rem);
}
.tab-lite-prev-enter-from {
  opacity: 0;
  transform: translateX(-3rem);
}
.tab-next-leave-active,
.tab-prev-leave-active {
  pointer-events: none;
  transition: opacity var(--transition-duration-fast) var(--ease-out), transform var(--transition-duration-fast) var(--ease-out);
}
.tab-next-leave-to {
  opacity: 0;
  transform: perspective(75rem) translateX(-3rem) translateZ(-10rem);
}
.tab-prev-leave-to {
  opacity: 0;
  transform: perspective(75rem) translateX(3rem) translateZ(-10rem);
}
.tab-lite-next-leave-active,
.tab-lite-prev-leave-active {
  display: none;
}

/* Slams down from in front of the screen, holds, and lifts off; its ring bursts on impact. */
.merged-stamp {
  animation: merged-stamp 1900ms var(--ease-out) both;
}
.merged-stamp::after {
  animation-delay: 300ms;
}
@keyframes merged-stamp {
  0% { opacity: 0; transform: scale(4) rotate(-20deg); }
  16% { opacity: 1; transform: scale(0.9) rotate(-7deg); }
  22% { transform: scale(1.05) rotate(-7deg); }
  28%, 80% { opacity: 1; transform: scale(1) rotate(-7deg); }
  100% { opacity: 0; transform: scale(1.1) rotate(-7deg); }
}
</style>
