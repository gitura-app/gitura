<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { onMounted, computed, markRaw, nextTick, provide, reactive, ref, watch, watchEffect } from 'vue'
import { ChevronLeft, ChevronRight, Copy, ListTree, FileCheck2, GitFork, History, Info, MessageSquarePlus, Send, Trash2 } from '@lucide/vue'
import { Checkbox } from '@/components/ui/checkbox'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import Reveal from '@/components/motion/Reveal.vue'
import { PageState, PageToolbar } from '@/components/layout'
import { loaderShown, SWAP } from '@/components/motion/motion'
import { confetti, reducedMotion } from '@/components/motion/wow'
import { Textarea } from '@/components/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import DiffFileSidebar from './DiffFileSidebar.vue'
import DiffFileListHeader from './DiffFileListHeader.vue'
import DiffDisplayMenu from './DiffDisplayMenu.vue'
import DiffFileView from './DiffFileView.vue'
import ReviewSubmittedNote from './ReviewSubmittedNote.vue'
import VerdictPicker, { type Verdict } from './VerdictPicker.vue'
import SubmoduleReviewChoices, { inFlightReview, keepChoices, submitBlocker, submoduleRequest, type SubmoduleChoice } from './SubmoduleReviewChoices.vue'
import type { DraftActions } from './DiffDraftComment.vue'
import { useDiffReview } from '@/composables/useDiffReview'
import { useViewShortcuts } from '@/composables/useViewShortcuts'
import { useReviewTabs } from '@/composables/useReviewTabs'
import { useKeybindings, keyLabel } from '@/composables/useKeybindings'
import type * as model from '@/types/model'
import { hideWhitespaceChanges, type LineSelection, type UnsentComments } from '@/lib/diff/diffLayout'
import { toast } from 'vue-sonner'
import { until, useLocalStorage } from '@vueuse/core'
import PaneResizer from '@/components/shell/PaneResizer.vue'
import { usePaneWidth } from '@/composables/usePaneWidth'
import { toggleRef } from '@/composables/useToggles'
import { useMobile, usePaneBack } from '@/composables/useMobile'
import { desktop } from '@/lib/platform/desktop'
import { SubmoduleDrafts } from '@/api/pr'
import { defaultCommandFor, loadDefaultCommands } from '@/composables/useCommands'
import { copyText, openExternal } from '@/lib/platform/openExternal'
import { formatLocalReview } from '@/lib/pr/localReview'
import { draftIdentity } from '@/lib/agents/guide'
import { isTestFile } from '@/lib/diff/testFiles'
import { fileKey, flattenFileTree, isPointer, keyOf, repoOf } from '@/lib/diff/fileTree'
import { BACKWARDS_NOTICE, DIVERGED_NOTICE, groupedTree, groupSubmodules, prLabel, submoduleNotices } from '@/lib/diff/submodules'

const { tabBadges } = useReviewTabs()

const props = defineProps<{
  threads: model.CommentThreadDTO[]
  showThreads: boolean
  /** GitHub rejects approve/request-changes from the PR author. */
  isOwnPr: boolean
  headSha: string
  /** The Files view is on screen; its [ and ] shortcuts only apply then. */
  active: boolean
  /** Half-written inline comments; owned by the page so a refresh doesn't drop them. */
  unsentComments: UnsentComments
  /** Reviewing a local working tree: comments go to a command or the clipboard instead of GitHub. */
  local?: boolean
  /** Files and lines a guided review points at: the first opens on load, and its lines are highlighted. */
  focus?: model.GuideFocus[]
  /** The local review session drafts are written in, so a draft landing after a checkout switch is refused. */
  session?: number
  /** Where the toolbar goes while the Files view is on screen, so a guided review's bar holds it instead of a second row. */
  toolbarTarget?: string
}>()

const emit = defineEmits<{
  (e: 'resolve', rootId: number): void
  (e: 'unresolve', rootId: number): void
  (e: 'reply-sent', comment: model.ReviewCommentDTO): void
  /** New threads were created on GitHub; the parent should re-fetch them. */
  (e: 'threads-changed'): void
  (e: 'update:showThreads', value: boolean): void
  (e: 'ran'): void
  /** Drafts that just went out, in a submitted review or to a command; token is the one its `submitting` carried. */
  (e: 'sent', token: symbol, drafts: model.DraftCommentDTO[]): void
  /** A review, comment or command run starts sending the drafts its `sent`, with the same token, will report. */
  (e: 'submitting', token: symbol): void
  /** A draft add starts; its `draft-added`, with the same token, follows if it lands. */
  (e: 'draft-adding', token: symbol): void
  (e: 'draft-added', token: symbol, draft: model.DraftCommentDTO): void
  (e: 'draft-edited', from: model.DraftCommentDTO, to: model.DraftCommentDTO): void
}>()

const {
  files,
  visibleFiles,
  startFile,
  unviewedCount,
  viewedError,
  loadViewed,
  hideViewed,
  hideTests,
  currentFileIndex,
  filesLoading,
  filesError,
  currentFileKey,
  currentFile,
  shownFile,
  currentDiff,
  diffLoading,
  diffError,
  pendingReview,
  canGoPrev,
  canGoNext,
  loadFiles,
  selectFile,
  nextFile,
  prevFile,
  setViewedMany,
  viewedSaving,
  autoViewTests,
  addDraftComment,
  postImmediateComment,
  submitReview,
  discardPendingReview,
  loadPendingReview,
  draftIndex,
  updateDraftComment,
  deleteDraftComment,
  draftsSettled,
} = useDiffReview(props.local)

const allViewed = () => files.value.length > 0 && files.value.every((f) => f.viewed)
const justViewed = ref(new Set<string>())
let justViewedTimer: ReturnType<typeof setTimeout> | undefined

/** A save the user asked for, of files by `fileKey`: the files just marked show it off, and the one that completes the review fires confetti once saved. */
async function saveViewed(keys: string[], viewed: boolean): Promise<void> {
  const wasDone = allViewed()
  const marked = viewed ? files.value.filter((f) => keys.includes(fileKey(f)) && !f.viewed).map(fileKey) : []
  const saving = setViewedMany(keys, viewed)
  if (marked.length && marked.length <= 15) {
    justViewed.value = new Set(marked)
    clearTimeout(justViewedTimer)
    justViewedTimer = setTimeout(() => (justViewed.value = new Set()), 1500)
  }
  await saving
  if (viewed && !wasDone && allViewed()) confetti(document.querySelector('#viewed-toggle:not([inert] *)'))
}

// Marking a file viewed moves on to the next shown file, while the save finishes in the background.
async function toggleViewed(file: model.PRFileDTO, viewed: boolean): Promise<void> {
  const keepFocus = document.activeElement?.id === 'viewed-toggle'
  const saving = saveViewed([fileKey(file)], viewed)
  if (viewed && canGoNext.value) {
    void nextFile().then(async () => {
      if (!keepFocus) return
      await nextTick()
      // The file being left is still fading out, with a checkbox of its own.
      document.querySelector<HTMLElement>('#viewed-toggle:not([inert] *)')?.focus()
    })
  } else if (viewed) {
    const filtered = hideViewed.value || hideTests.value
    toast(startFile.value && !startFile.value.viewed
      ? 'Last file reached; some earlier files are not viewed yet'
      : filtered ? 'All shown files viewed' : 'All files viewed')
  }
  try {
    await saving
  } catch (err) {
    toast.error(`Could not update viewed state for ${file.filename}: ${errorMessage(err)}`)
  }
}

async function markViewed(keys: string[], viewed: boolean, byUser = false): Promise<void> {
  try {
    await (byUser ? saveViewed(keys, viewed) : setViewedMany(keys, viewed))
  } catch (err) {
    toast.error(`Could not update viewed state: ${errorMessage(err)}`)
  }
}

// Runs once per load (not on every viewed change), so a rejected save is not retried in a loop.
watch(() => hideTests.value && autoViewTests.value && !filesLoading.value && !viewedError.value && files.value.length > 0, (ready) => {
  if (ready) void markViewed(files.value.filter((f) => isTestFile(f.filename)).map(fileKey), true)
})

watchEffect(() => {
  tabBadges.files = unviewedCount.value
})

const notices = computed(() => (shownFile.value ? submoduleNotices(shownFile.value, files.value, !!props.local) : null))
const shownRepo = computed(() => (shownFile.value ? repoOf(shownFile.value) : ''))
const viewedLocalTitle = computed(() => {
  if (props.local || !shownFile.value?.viewed_local) return undefined
  const holder = files.value.find((f) => isPointer(f) && f.filename === shownRepo.value)
  if (holder?.submodule_pr) return `Kept in gitura only: this file is outside ${holder.submodule_pr}`
  return holder?.submodule_pr_unknown ? "Kept in gitura only: couldn't check this submodule for a pull request" : 'Kept in gitura only: this submodule has no pull request to mark it on'
})

const submoduleRange = computed(() => {
  const repo = shownRepo.value
  return repo ? files.value.find((f) => isPointer(f) && f.filename === repo)?.submodule_range : undefined
})
// The head and range the shown diff was loaded at: a refresh moves both before the diff it reloads arrives.
const diffPin = ref<{ headSha: string; range?: string }>({ headSha: '' })
watch([currentDiff, () => shownFile.value && fileKey(shownFile.value)], () => {
  diffPin.value = { headSha: props.headSha, range: submoduleRange.value }
}, { immediate: true })
// The PR head of the diff on screen; '' until the first load settles, while a refresh reloads it, or after a
// load failed and the last diff stays up, so a guided verdict never vouches for code the reviewer didn't see.
const settled = ref(false)
const reloading = ref(false)
const renderedHead = computed(() => {
  if (props.local || !settled.value || reloading.value || filesLoading.value || filesError.value || diffError.value) return ''
  return files.value.length && !currentDiff.value ? '' : diffPin.value.headSha
})
// Review threads are on the loaded PR's own files by path; a submodule file sharing their path has none.
const threadsForFile = computed(() => props.threads.filter((t) => shownFile.value && !shownRepo.value && t.path === shownFile.value.filename))
const currentFilePosition = computed(() => currentFileIndex.value + 1)
const filePositionLabel = computed(() => (currentFilePosition.value > 0 ? `File ${currentFilePosition.value} of ${files.value.length}` : 'Select a file'))
const changeKeysHint = computed(() => `${keyLabel(bindings.value.prevChange)} ${keyLabel(bindings.value.nextChange)} step through changes`)
const shownDir = computed(() => shownFile.value?.filename.split('/').slice(0, -1).join('/') ?? '')
const shownBase = computed(() => shownFile.value?.filename.split('/').pop() ?? '')
const shownSending = computed(() => !!shownFile.value && !!props.unsentComments.get(fileKey(shownFile.value))?.sending)

function statusLabel(status: string): string {
  switch (status) {
    case 'added': return 'Added'
    case 'removed': return 'Deleted'
    case 'renamed': return 'Renamed'
    case 'copied': return 'Copied'
    case 'submodule': return 'Submodule'
    default: return 'Modified'
  }
}

function statusVariant(status: string): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (status) {
    case 'added': return 'default'
    case 'removed': return 'destructive'
    case 'renamed':
    case 'copied': return 'secondary'
    default: return 'outline'
  }
}
const draftKey = (c: model.DraftCommentDTO) => keyOf(c.submodule ?? '', c.path, !!c.pointer)
const draftsForFile = computed(() => {
  const key = shownFile.value && fileKey(shownFile.value)
  return (pendingReview.value?.comments ?? []).filter((c) => draftKey(c) === key)
})
// Threads count on the main-repository rows at their path only, so submodule rows sharing it count none.
const unresolvedCounts = computed(() => {
  const byPath: Record<string, number> = {}
  for (const t of props.threads) {
    if (!t.resolved) byPath[t.path] = (byPath[t.path] ?? 0) + 1
  }
  return Object.fromEntries(files.value.filter((f) => !repoOf(f) && byPath[f.filename]).map((f) => [fileKey(f), byPath[f.filename]]))
})
const { width: sidebarWidth, min: sidebarMin, max: sidebarMax } = usePaneWidth('gitura.diffSidebarWidth', 256, 180, 0.4, 640)
// A guided stop already points at its files, so there the list starts hidden and keeps its own setting.
const fileListOpen = props.toolbarTarget ? useLocalStorage('gitura.guideFileList', false) : useLocalStorage('gitura.diffFileList', true)
// A guided review's bar doesn't line up with the file list, so there the count and filter stay in the list.
const listHeaderInToolbar = computed(() => (fileListOpen.value || mobile.value) && !props.toolbarTarget && !(filesError.value && !files.value.length))
// A phone shows the file list or one file's diff, never both.
const mobile = useMobile()
const diffOpen = ref(false)
usePaneBack(() => props.active && diffOpen.value, 'Back to files', () => (diffOpen.value = false))
function openFile(key: string): void {
  diffOpen.value = true
  void selectFile(key)
}
const wrapLines = toggleRef('wrap_lines')
const hideWhitespace = toggleRef('hide_whitespace')
const shownDiff = computed(() =>
  hideWhitespace.value && currentDiff.value ? { ...currentDiff.value, hunks: hideWhitespaceChanges(currentDiff.value.hunks ?? []) } : currentDiff.value,
)

const pendingCount = computed(() => pendingReview.value?.comments?.length ?? 0)
// An unsettled submit may have left a pending review on GitHub even with no drafts here.
const canDiscard = computed(() => !!pendingReview.value?.has_pending || !!pendingReview.value?.in_flight_review)
const draftsStale = computed(() => {
  const pinned = pendingReview.value?.head_sha
  return !!pinned && !!props.headSha && pinned !== props.headSha
})
// Only drafts on the PR's own files are pinned to its head; a submodule's are placed by their range.
const shownDraftsStale = computed(() => draftsStale.value && !shownRepo.value)

// ── Review submit panel state ──────────────────────────────────────────────
// A dialog is still fading out while the review empties: it lists a snapshot taken when it opens, and resets on the next open.
const dialog = reactive({ comments: [] as model.DraftCommentDTO[], staleSha: '' })
let submitted = false
let discarded = false
function snapshotReview(): void {
  dialog.comments = pendingReview.value?.comments ?? []
  dialog.staleSha = draftsStale.value ? pendingReview.value?.head_sha.slice(0, 7) ?? '' : ''
}
async function openSubmitPanel(): Promise<void> {
  if (submitted) {
    submitted = submitLoading.value = false
    reviewBody.value = ''
    verdict.value = 'COMMENT'
    submoduleChoices.value = {}
  }
  snapshotReview()
  submitPanelOpen.value = true
  if (props.local) return
  // Opened before the first sync of the pending review: its drafts, and the choices they need, are still on the way.
  submoduleDraftsLoading.value = true
  await firstSync
  snapshotReview()
  void loadSubmoduleDrafts()
}
let draftsRequest = 0
/** `retry` looks up again a submodule PR whose lookup failed, without waiting out the backend's backoff. */
async function loadSubmoduleDrafts(retry = false): Promise<void> {
  const request = ++draftsRequest
  submoduleDrafts.value = []
  submoduleDraftsError.value = ''
  submoduleDraftsLoading.value = !!pendingReview.value?.comments?.some((c) => c.submodule)
  if (!submoduleDraftsLoading.value) return
  try {
    const drafts = await SubmoduleDrafts(retry)
    if (request !== draftsRequest) return
    submoduleDrafts.value = drafts
    submoduleChoices.value = keepChoices(drafts, submoduleChoices.value)
    // The backend looked a submodule's PR up again and found otherwise: the file list's routing and Viewed marks are stale.
    const pointers = new Map(files.value.filter(isPointer).map((f) => [f.filename, f]))
    const moved = (d: model.SubmoduleDraftsDTO, p = pointers.get(d.path)) =>
      !!p && ((p.submodule_pr ?? '') !== (d.pr ?? '') || !!p.submodule_pr_unknown !== !!d.pr_unknown)
    if (drafts.some((d) => d.rerouted || moved(d))) void loadFiles()
  } catch (err) {
    if (request === draftsRequest) submoduleDraftsError.value = errorMessage(err)
  } finally {
    if (request === draftsRequest) submoduleDraftsLoading.value = false
  }
}
function openDiscardDialog(): void {
  if (discarded) discarded = discardLoading.value = false
  snapshotReview()
  discardDialogOpen.value = true
}
const submitPanelOpen = ref(false)
const verdict = ref<Verdict>('COMMENT')
const reviewBody = ref('')
const submitLoading = ref(false)
const submoduleDrafts = ref<model.SubmoduleDraftsDTO[]>([])
const submoduleChoices = ref<Record<string, SubmoduleChoice>>({})
const submoduleDraftsLoading = ref(false)
const submoduleDraftsError = ref('')
watch(() => pendingReview.value?.in_flight_review, (r) => {
  const held = inFlightReview(r)
  if (held) [verdict.value, reviewBody.value] = [held.verdict, held.body]
}, { immediate: true })

const submitBlocked = computed(() =>
  submitBlocker(verdict.value, reviewBody.value, pendingReview.value?.comments ?? [], submoduleDrafts.value, submoduleChoices.value),
)
const canSubmit = computed(
  () => !submitLoading.value && !submoduleDraftsLoading.value && !submoduleDraftsError.value && !submitBlocked.value,
)

// ── Discard confirmation dialog ────────────────────────────────────────────
const discardDialogOpen = ref(false)
const discardLoading = ref(false)

// Provide pending-review state to deep descendants (e.g. InlineCommentForm)
provide('hasPendingReview', computed(() => pendingReview.value?.has_pending ?? false))
provide('localReview', props.local)
async function editDraft(draft: model.DraftCommentDTO, base: string, next: string): Promise<void> {
  await updateDraftComment(draft, base, next)
  emit('draft-edited', { ...draft, body: base }, { ...draft, body: next })
}
provide<DraftActions>('draftActions', { indexOf: draftIndex, update: editDraft, remove: deleteDraftComment, ran: () => emit('ran') })

// Holding two diffs at once drops frames once either is large: then the old one goes in one frame and only the new one moves.
const HEAVY_DIFF_LINES = 200
const diffLines = (diff: model.ParsedDiffDTO | null) => (diff?.hunks ?? []).reduce((n, h) => n + h.lines.length, 0)
const heavySwap = ref(false)
watch(currentDiff, (next, previous) => {
  heavySwap.value = Math.max(diffLines(next), diffLines(previous)) > HEAVY_DIFF_LINES
}, { flush: 'sync' })

// A file further down the tree springs in from below, over the open one as it leaves upward; one further up, the other way.
// Transform only: fading a pane-sized diff while it moves halves the frame rate.
const treeOrder = computed(() => flattenFileTree(groupedTree(groupSubmodules(files.value)), new Set<string>()).flatMap((row) => (row.type === 'file' ? [fileKey(row.file)] : [])))
const swapDown = ref(true)
watch(() => shownFile.value && fileKey(shownFile.value), (next, previous) => {
  if (next && previous) swapDown.value = treeOrder.value.indexOf(next) > treeOrder.value.indexOf(previous)
}, { flush: 'sync' })
const fileSwap = computed(() => heavySwap.value
  ? {
      enterActiveClass: 'transition-[translate] duration-show ease-spring',
      enterFromClass: swapDown.value ? 'translate-y-10' : '-translate-y-10',
      leaveActiveClass: 'hidden',
    }
  : {
      enterActiveClass: 'bg-background transition-[translate,scale] duration-show ease-spring',
      enterFromClass: `${swapDown.value ? 'translate-y-24' : '-translate-y-24'} scale-95`,
      leaveActiveClass: 'pointer-events-none absolute inset-0 transition-[translate] duration-base',
      leaveToClass: swapDown.value ? '-translate-y-16' : 'translate-y-16',
    })

// Coming to the Files view wipes the diff in from behind a cover; re-keyed so every arrival replays it.
const wipe = ref(0)
watch(() => props.active && !!shownFile.value, (shown) => {
  if (shown && !reducedMotion()) wipe.value++
}, { immediate: true })

/** Where the paper plane takes off from, in window coordinates. */
const flight = ref<{ x: number; y: number } | null>(null)
function sendOff(from: DOMRect): void {
  if (!reducedMotion()) flight.value = { x: from.x + from.width / 2, y: from.y + from.height / 2 }
}
const changedKeys = computed(() => new Set(files.value.map(fileKey)))

// ── Guided review focus ───────────────────────────────────────────────────
const activeFocus = ref<model.GuideFocus | null>(null)
const shownFocus = computed<LineSelection | null>(() => {
  const file = shownFile.value
  if (!file || repoOf(file)) return null
  const at = (f: model.GuideFocus | null | undefined) => !!f?.start_line && f.path === file.filename
  const f = at(activeFocus.value) ? activeFocus.value : props.focus?.find(at)
  return f?.start_line ? { side: f.side === 'LEFT' ? 'LEFT' : 'RIGHT', from: f.start_line, to: f.end_line || f.start_line } : null
})
/** Opens the file a focus entry names, scrolled to its lines; false when the change has no such file. */
// Set while showFocus opens its file, so entering Files for it doesn't jump to the first unviewed file instead.
let focusOpening = false
async function showFocus(f: model.GuideFocus): Promise<boolean> {
  // A path can name a submodule's pointer row; a regular file at that path wins.
  const rows = files.value.filter((file) => !repoOf(file) && file.filename === f.path)
  const row = rows.find((file) => !isPointer(file)) ?? rows[0]
  if (!row) return false
  const key = fileKey(row)
  activeFocus.value = f
  diffOpen.value = true
  focusOpening = true
  try {
    await selectFile(key)
  } finally {
    focusOpening = false
  }
  return true
}

// ── Lifecycle ─────────────────────────────────────────────────────────────
let firstSync: Promise<void> = Promise.resolve()
onMounted(() => {
  firstSync = loadFiles().then(async () => void (await loadPendingReview()))
  void firstSync.then(() => props.focus?.[0] && showFocus(props.focus[0])).finally(() => (settled.value = true))
})

// ── Comment handlers ──────────────────────────────────────────────────────
/** `comment` carries the head and file its form was opened on, so the backend refuses it if the code moved since. */
async function postComment(comment: model.DraftCommentDTO, mode: 'draft' | 'immediate'): Promise<boolean> {
  try {
    if (mode === 'draft') {
      const token = Symbol('draft')
      emit('draft-adding', token)
      await addDraftComment(props.session ? { ...comment, session: props.session } : comment)
      emit('draft-added', token, comment)
      toast('Comment added to review')
    } else {
      const token = Symbol('comment')
      emit('submitting', token)
      const url = (await postImmediateComment(comment)).html_url
      emit('sent', token, [comment])
      toast(url ? `Comment posted on ${prLabel(url)}` : 'Comment posted', url ? { action: { label: 'Open', onClick: () => openExternal(url) } } : {})
      emit('threads-changed')
      // Checking the submodule PR again can move or dismiss Viewed marks.
      void loadFiles()
    }
    return true
  } catch (err) {
    const message = errorMessage(err)
    const moved = message.includes('conflict:') && !!comment.head_sha && comment.head_sha !== props.headSha
    toast.error(moved ? 'The code changed since this comment was placed. Your text is kept: place the comment again on the current diff.' : 'Could not post the comment: ' + message)
    return false
  }
}

// ── Submit review ─────────────────────────────────────────────────────────
async function handleSubmitReview(event: MouseEvent): Promise<void> {
  const from = (event.currentTarget as HTMLElement).getBoundingClientRect()
  submitLoading.value = true
  const drafts = pendingReview.value?.comments ?? []
  const token = Symbol('review')
  emit('submitting', token)
  try {
    const result = await submitReview({
      verdict: verdict.value,
      body: reviewBody.value,
      submodules: submoduleRequest(submoduleDrafts.value, submoduleChoices.value),
    })
    submitted = true
    submitPanelOpen.value = false
    sendOff(from)
    emit('sent', token, drafts)
    if (verdict.value === 'APPROVE') confetti()
    const extra = !!result.submodule_review_urls?.length || !!result.submodule_comment_urls?.length || !!result.folded_comments
    toast('Review submitted', extra ? { description: markRaw(ReviewSubmittedNote), componentProps: { result }, duration: 10000 } : {})
    emit('threads-changed')
    void loadFiles()
  } catch (err) {
    const before = pendingCount.value
    // Drafts already posted to a submodule PR before the failure leave the pending review; a submodule PR found
    // closed or moved on no longer takes comments or Viewed marks, which the file list shows too.
    const synced = await loadPendingReview()
    await Promise.all([loadSubmoduleDrafts(), errorMessage(err).includes('conflict:') && loadFiles()])
    snapshotReview()
    const left = new Set((pendingReview.value?.comments ?? []).map(draftIdentity))
    const posted = synced ? drafts.filter((d) => !left.has(draftIdentity(d))) : []
    if (posted.length) emit('sent', token, posted)
    toast.error('Could not submit the review: ' + errorMessage(err), pendingCount.value < before ? { description: 'Some comments were already posted and are no longer pending.' } : {})
    submitLoading.value = false
  }
}

// ── Local review: hand comments to a command or the clipboard ────────────
const commands = ref<model.CommandDTO[]>([])
const commandName = ref('')
const localMarkdown = computed(() => formatLocalReview(pendingReview.value?.comments ?? []))

async function openLocalPanel(): Promise<void> {
  void openSubmitPanel()
  try {
    commands.value = await (await desktop()).GetCommands()
    await loadDefaultCommands()
    const fallback = defaultCommandFor('review')
    if (!commands.value.some((c) => c.name === commandName.value)) {
      commandName.value = commands.value.some((c) => c.name === fallback) ? fallback : commands.value[0]?.name ?? ''
    }
  } catch (err) {
    toast.error('Could not load commands: ' + errorMessage(err))
  }
}

async function copyLocalReview(): Promise<void> {
  try {
    await copyText(localMarkdown.value)
    toast('Comments copied as markdown')
  } catch {
    toast.error('Could not copy to the clipboard')
  }
}

async function sendLocalReview(event: MouseEvent): Promise<void> {
  const from = (event.currentTarget as HTMLElement).getBoundingClientRect()
  submitLoading.value = true
  const drafts = pendingReview.value?.comments ?? []
  const token = Symbol('run')
  emit('submitting', token)
  try {
    await (await desktop()).RunCommands([commandName.value], localMarkdown.value, {} as model.RunContext)
    emit('sent', token, drafts)
    await discardPendingReview()
    submitted = true
    submitPanelOpen.value = false
    sendOff(from)
    emit('ran')
  } catch (err) {
    toast.error('Could not run the command: ' + errorMessage(err))
    submitLoading.value = false
  }
}

// ── Discard review ────────────────────────────────────────────────────────
async function handleDiscardReview(): Promise<void> {
  discardLoading.value = true
  try {
    await discardPendingReview()
    discarded = true
    discardDialogOpen.value = false
    toast('Review discarded')
  } catch (err) {
    toast.error('Could not discard the review: ' + errorMessage(err))
    discardLoading.value = false
  }
}

async function reload(): Promise<void> {
  const selectedKey = currentFileKey.value
  reloading.value = true
  try {
    await Promise.all([
      loadFiles(),
      loadPendingReview(),
    ])

    if (selectedKey && changedKeys.value.has(selectedKey)) {
      await selectFile(selectedKey, true)
    } else if (startFile.value) {
      await selectFile(fileKey(startFile.value))
    }
  } finally {
    reloading.value = false
  }

  if (filesError.value) {
    throw new Error(filesError.value)
  }
  if (diffError.value) {
    throw new Error(diffError.value)
  }
}

// Coming back to Files while the open file is already viewed picks up at the first unviewed one;
// a file still being reviewed stays open. Either way focus lands in the diff, so keys scroll it straight away.
watch(() => props.active, async (active) => {
  if (!active) return
  const from = document.activeElement
  const start = startFile.value
  if (currentFile.value?.viewed && start && !start.viewed && !focusOpening) await selectFile(fileKey(start))
  await nextTick()
  // Focus moved by the user while the file loaded stays put; body means the view they left hid it.
  const now = document.activeElement
  if (props.active && (now === from || now === document.body)) fileView.value?.focus()
})

// ── Keyboard nav ──────────────────────────────────────────────────────────
const { bindings } = useKeybindings()
const fileView = ref<InstanceType<typeof DiffFileView> | null>(null)
async function jumpChange(dir: 1 | -1): Promise<void> {
  if (fileView.value?.jumpChange(dir)) return
  if (dir > 0) {
    if (canGoNext.value) await nextFile()
    return
  }
  if (!canGoPrev.value) return
  await prevFile()
  await nextTick()
  // Going back lands on the file's last change, so the next p carries on through it.
  if (!diffError.value && shownFile.value && fileKey(shownFile.value) === currentFileKey.value) fileView.value?.jumpChange(1, true)
}
function toggleShownViewed(): void {
  const file = shownFile.value
  if (file && !viewedSaving.value.has(fileKey(file))) void toggleViewed(file, !file.viewed)
}
useViewShortcuts(() => props.active, () => ({
  [bindings.value.nextFile]: nextFile,
  [bindings.value.prevFile]: prevFile,
  [bindings.value.nextChange]: () => jumpChange(1),
  [bindings.value.prevChange]: () => jumpChange(-1),
  [bindings.value.toggleViewed]: toggleShownViewed,
}))

// ── Exposed interface for parent ──────────────────────────────────────────
const commentSending = computed(() => [...props.unsentComments.values()].some((c) => c.sending))
/**
 * Settles once no draft write and no comment box is on its way. A box posting now keeps its sending mark until
 * GitHub answers, then reports it sent or keeps it unsent, so a switch counted after this loses neither.
 */
async function commentsSettled(): Promise<void> {
  for (;;) {
    await draftsSettled()
    if (!commentSending.value) return
    await until(commentSending).toBe(false)
  }
}

/** Pending drafts plus comment forms holding text that isn't in the review yet. */
function unsentCount(): number {
  fileView.value?.stash()
  return pendingCount.value + [...props.unsentComments.values()].filter((c) => !c.sending).length
}

/** Drops the highlighted focus, for a stop on the same change that has none. */
function clearFocus(): void {
  activeFocus.value = null
}

// The diff on screen failed to load, as opposed to still loading.
const loadFailed = computed(() => !!filesError.value || !!diffError.value)

defineExpose({ canGoPrev, canGoNext, prevFile, nextFile, files, reload, showFocus, clearFocus, renderedHead, loadFailed, pendingCount, unsentCount, draftsSettled: commentsSettled, discardPendingReview })
</script>

<template>
  <div
    class="flex flex-col outline-none"
  >
    <!-- ── Top toolbar ────────────────────────────────────────────────────── -->
    <Teleport defer :to="toolbarTarget || 'body'" :disabled="!toolbarTarget || !active">
      <!-- A container, so at narrow widths the path gives way and secondary controls drop their labels. -->
      <PageToolbar class="@container" :class="toolbarTarget && active && 'min-h-0 min-w-0 flex-1 shrink border-0 p-0'">
        <!-- Open, it spans the file list's width, so the file's controls line up with its diff. -->
        <div
          class="flex shrink-0 items-center gap-2"
          :class="[
            listHeaderInToolbar && 'relative -ml-3 self-stretch border-r border-border px-3 max-md:mx-0 max-md:w-auto! max-md:border-r-0 max-md:px-0',
            !diffOpen && 'max-md:flex-1',
          ]"
          :style="listHeaderInToolbar ? { width: `${sidebarWidth}px` } : undefined"
        >
          <Button
            variant="ghost"
            size="icon-xs"
            class="max-md:hidden"
            :class="fileListOpen ? 'text-foreground' : 'text-muted-foreground'"
            :aria-pressed="fileListOpen"
            aria-label="File list"
            title="File list"
            @click="fileListOpen = !fileListOpen"
          ><ListTree class="size-4" /></Button>
          <DiffFileListHeader
            v-if="listHeaderInToolbar"
            :class="diffOpen && 'max-md:hidden'"
            :files="files"
            :viewed-error="viewedError"
            :loading="filesLoading && !files.length"
            @retry-viewed="loadViewed"
          />
          <DiffDisplayMenu
            v-model:hide-viewed="hideViewed"
            v-model:hide-tests="hideTests"
            v-model:wrap-lines="wrapLines"
            v-model:hide-whitespace="hideWhitespace"
            :show-threads="showThreads"
            :files="files"
            :visible-files="visibleFiles"
            :local="local"
            @update:show-threads="(v: boolean) => emit('update:showThreads', v)"
          />
        </div>
        <!-- The step buttons lead, so they stay put while the path's length changes from file to file. -->
        <div class="flex min-w-0 flex-1 items-center gap-1" :class="!diffOpen && 'max-md:hidden'">
          <Button variant="ghost" size="icon-xs" :disabled="!canGoPrev" aria-label="Previous file" :title="`Previous file (${keyLabel(bindings.prevFile)})`" @click="prevFile">
            <ChevronLeft class="h-4 w-4" />
          </Button>
          <Button variant="ghost" size="icon-xs" :disabled="!canGoNext" aria-label="Next file" :title="`Next file (${keyLabel(bindings.nextFile)})`" @click="nextFile">
            <ChevronRight class="h-4 w-4" />
          </Button>
          <template v-if="shownFile">
            <Badge :variant="statusVariant(shownFile.status)" size="sm" class="ml-1 max-md:hidden">
              {{ statusLabel(shownFile.status) }}
            </Badge>
            <!-- The directory truncates from its start, so the base name and the end of its folder stay. Re-keyed so the sheen plays for each file. -->
            <span
              :key="fileKey(shownFile)"
              class="relative flex min-w-0 font-mono text-xs font-medium wow-sheen"
              :title="`${shownFile.filename}\n${filePositionLabel} · ${changeKeysHint}`"
            >
              <span v-if="shownDir" class="min-w-0 truncate text-left text-muted-foreground [direction:rtl]"><bdi>{{ shownDir }}/</bdi></span>
              <span class="max-w-full shrink-0 truncate">{{ shownBase }}</span>
              <span class="sr-only">, {{ filePositionLabel }}</span>
            </span>
          </template>
          <span v-else class="truncate px-1 text-xs text-muted-foreground tabular-nums" :title="changeKeysHint">{{ filePositionLabel }}</span>
        </div>

        <!-- Left of the file actions, so revealing them moves nothing to their right. -->
        <Reveal axis="x" :open="pendingCount > 0" class="shrink-0" :class="{ '-ml-2': !pendingCount }">
          <Badge variant="secondary" size="sm" class="tabular-nums">
            {{ pendingCount }} pending
          </Badge>
        </Reveal>
        <Reveal axis="x" :open="canDiscard" class="shrink-0" :class="{ '-ml-2': !canDiscard }">
          <!-- The ring is inset because the reveal clips at the button's edge. -->
          <Button
            variant="ghost"
            size="icon-xs"
            class="text-destructive hover:text-destructive focus-visible:ring-inset"
            aria-label="Discard pending review"
            title="Discard pending review"
            @click="openDiscardDialog"
          >
            <Trash2 class="h-4 w-4" />
          </Button>
        </Reveal>
        <template v-if="shownFile">
          <span v-if="!shownFile.is_binary && shownFile.changes > 0" class="flex shrink-0 gap-2 px-1 tabular-nums max-md:hidden">
            <span class="text-diff-add">+{{ shownFile.additions }}</span>
            <span class="text-diff-del">-{{ shownFile.deletions }}</span>
          </span>
          <Button
            variant="ghost"
            size="icon-xs"
            class="text-muted-foreground"
            :class="!diffOpen && 'max-md:hidden'"
            title="Comment on this file"
            aria-label="Comment on this file"
            :disabled="shownSending"
            @click="fileView?.commentOnFile()"
          >
            <MessageSquarePlus />
          </Button>
          <label
            class="flex shrink-0 cursor-pointer select-none items-center gap-1.5 border-l border-border pl-2 text-muted-foreground"
            :class="!diffOpen && 'max-md:hidden'"
            :title="`${shownFile.viewed ? 'Mark as not viewed' : 'Mark as viewed and go to the next file'} (${keyLabel(bindings.toggleViewed)})`"
          >
            <span class="relative flex rounded-sm" :class="{ 'wow-ring': justViewed.has(fileKey(shownFile)) }">
              <Checkbox
                id="viewed-toggle"
                :model-value="shownFile.viewed"
                :disabled="viewedSaving.has(fileKey(shownFile))"
                @update:model-value="(v) => shownFile && toggleViewed(shownFile, v === true)"
              />
            </span>
            <span class="@max-3xl:sr-only" :title="viewedLocalTitle">Viewed<span v-if="viewedLocalTitle" class="sr-only"> (gitura only)</span></span>
            <!-- Always takes its room, so the checkbox doesn't move on files whose mark stays in gitura. -->
            <span
              aria-hidden="true"
              class="size-1.5 shrink-0 rounded-full bg-muted-foreground"
              :class="{ invisible: !viewedLocalTitle }"
              :title="viewedLocalTitle"
            />
          </label>
        </template>

        <!-- The filled variant has no border; a clear one keeps the width the outline variant has. -->
        <Button
          :variant="pendingCount > 0 ? 'default' : 'outline'"
          size="xs"
          :class="{ 'border border-transparent': pendingCount > 0 }"
          :disabled="local && pendingCount === 0"
          @click="local ? openLocalPanel() : openSubmitPanel()"
        >
          <Send class="h-3.5 w-3.5" />
          <span v-if="local" class="@max-3xl:sr-only">Send comments</span>
          <!-- Both labels share one cell, so the button keeps its width when they swap. -->
          <span v-else class="grid text-center @max-3xl:sr-only">
            <span
              v-for="(label, pending) in ['Review changes', 'Finish review']"
              :key="label"
              class="[grid-area:1/1] transition-[opacity,visibility] duration-fast"
              :class="{ 'invisible opacity-0': (pendingCount > 0) !== !!pending }"
            >{{ label }}</span>
          </span>
        </Button>
      </PageToolbar>
    </Teleport>

    <div class="relative flex min-h-0 flex-1 flex-col">
      <Transition v-bind="SWAP">
        <!-- ── Error (files load) ─────────────────────────────────────────────── -->
        <!-- Only when there is nothing to show: a failed refresh keeps the files already loaded. -->
        <PageState v-if="filesError && !files.length" :error="filesError" :busy="filesLoading" @retry="loadFiles" />

        <!-- ── Main split ─────────────────────────────────────────────────────── -->
        <div v-else class="flex flex-1 min-h-0 overflow-hidden">
          <template v-if="fileListOpen || mobile">
            <div class="shrink-0 overflow-hidden" :class="diffOpen ? 'max-md:hidden' : 'max-md:w-full!'" :style="{ width: `${sidebarWidth}px` }">
              <DiffFileSidebar
                data-vim-pane
                class="max-md:border-r-0"
                :headerless="!toolbarTarget"
                v-model:hide-viewed="hideViewed"
                v-model:hide-tests="hideTests"
                :files="files"
                :visible-files="visibleFiles"
                :viewed-error="viewedError"
                :local="local"
                @retry-viewed="loadViewed"
                :comment-counts="unresolvedCounts"
                :selected-key="diffOpen || !mobile ? currentFileKey : null"
                :active="active"
                :loading="filesLoading && !files.length"
                :just-viewed="justViewed"
                @select="openFile"
                @set-viewed="(paths, viewed) => markViewed(paths, viewed, true)"
              />
            </div>
            <PaneResizer v-model="sidebarWidth" label="Resize file list" :min="sidebarMin" :max="sidebarMax" />
          </template>

          <!-- Diff panel: what it shows stays until the next file's diff is here, then the two trade places. -->
          <div class="relative flex-1 flex flex-col min-h-0 overflow-hidden" :class="!diffOpen && 'max-md:hidden'">
            <Transition v-bind="fileSwap" @before-leave="(el) => el.setAttribute('inert', '')">
              <!-- Diff error -->
              <PageState v-if="diffError" :error="diffError" :busy="diffLoading" @retry="currentFileKey && selectFile(currentFileKey)" />

              <!-- No file selected; blank while the first load runs, so the hint is not painted before the data -->
              <div v-else-if="!shownFile" class="flex flex-1">
                <template v-if="!filesLoading && !diffLoading">
                  <PageState v-if="files.length">Select a file to view its diff</PageState>
                  <PageState v-else :icon="FileCheck2" :title="local ? 'Nothing to review' : 'No changed files'">
                    <p>{{ local ? 'This scope has no changes. Edit a file or pick another scope.' : 'This pull request does not change any files.' }}</p>
                  </PageState>
                </template>
              </div>

              <!-- Diff content -->
              <DiffFileView
                data-vim-pane
                v-else
                ref="fileView"
                :key="fileKey(shownFile)"
                :inert="diffLoading || undefined"
                :file="shownFile"
                :diff="shownDiff"
                :commentable="true"
                :threads="threadsForFile"
                :drafts="draftsForFile"
                :drafts-stale="shownDraftsStale"
                :show-threads="showThreads"
                :wrap-lines="wrapLines"
                :unsent-comments="unsentComments"
                :head-sha="diffPin.headSha"
                :submodule-range="diffPin.range"
                :focus="shownFocus"
                class="flex-1 min-h-0 overflow-hidden"
                :post-comment="postComment"
                @resolve="emit('resolve', $event)"
                @unresolve="emit('unresolve', $event)"
                @reply-sent="emit('reply-sent', $event)"
                @ran="emit('ran')"
              >
                <template v-if="notices?.backwards || notices?.diverged || notices?.routing" #notices>
                  <p v-if="notices.backwards" class="flex items-center gap-1.5 text-warning">
                    <History class="h-3.5 w-3.5 shrink-0" />{{ BACKWARDS_NOTICE }}
                  </p>
                  <p v-if="notices.diverged" class="flex items-center gap-1.5 text-warning">
                    <GitFork class="h-3.5 w-3.5 shrink-0" />{{ DIVERGED_NOTICE }}
                  </p>
                  <p v-if="notices.routing" class="flex items-center gap-1.5">
                    <Info class="h-3.5 w-3.5 shrink-0" />
                    <span>{{ notices.routing.text }}
                      <a v-if="notices.routing.pr" :href="notices.routing.url" class="text-foreground underline underline-offset-2">{{ notices.routing.pr }}</a>{{ notices.routing.after }}</span>
                  </p>
                </template>
              </DiffFileView>
            </Transition>
            <div v-if="wipe" :key="wipe" aria-hidden="true" class="diff-wipe pointer-events-none absolute inset-0 z-20 bg-background" @animationend="wipe = 0" />
            <PageState
              loading="Loading diff…"
              class="pointer-events-none absolute inset-0 z-10 bg-background transition-[opacity,visibility]"
              :class="loaderShown(diffLoading)"
            />
          </div>
        </div>
      </Transition>
    </div>

    <Teleport to="body">
      <div
        v-if="flight"
        aria-hidden="true"
        class="send-off pointer-events-none fixed z-100 text-wow-2"
        :style="{ left: `${flight.x}px`, top: `${flight.y}px` }"
        @animationend="flight = null"
      >
        <Send class="size-8" />
      </div>
    </Teleport>

    <!-- ── Local review panel ─────────────────────────────────────────────── -->
    <Dialog v-if="local" :open="submitPanelOpen" @update:open="submitPanelOpen = $event">
      <DialogContent class="max-w-md max-h-[calc(100vh-2rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>Send comments</DialogTitle>
        </DialogHeader>
        <div v-if="dialog.comments.length" class="flex min-w-0 flex-col gap-1">
          <p class="text-xs font-medium text-muted-foreground">
            {{ dialog.comments.length }} pending comment{{ dialog.comments.length === 1 ? '' : 's' }}
          </p>
          <ul class="max-h-40 overflow-y-auto rounded-md border border-border text-xs">
            <li
              v-for="(c, i) in dialog.comments"
              :key="i"
              class="flex flex-col gap-0.5 border-b border-border px-2 py-1.5 last:border-b-0"
            >
              <span class="truncate font-mono text-muted-foreground">
                {{ c.path }}<template v-if="c.line">:{{ c.start_line ? `${c.start_line}–` : '' }}{{ c.line }}</template>
                <template v-if="c.submodule"> · submodule {{ c.submodule }}</template>
                <span v-if="!changedKeys.has(draftKey(c))" class="text-warning">· file no longer changed</span>
              </span>
              <span class="whitespace-pre-wrap break-words">{{ c.body }}</span>
            </li>
          </ul>
        </div>

        <div v-if="commands.length" class="flex items-center gap-2 text-sm">
          <span id="local-review-command" class="text-muted-foreground">Command</span>
          <Select v-model="commandName">
            <SelectTrigger aria-labelledby="local-review-command" class="h-8 flex-1">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="c in commands" :key="c.name" :value="c.name">{{ c.name }}</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <p v-else class="text-xs text-muted-foreground">Add a command in Settings to send comments straight to a tool such as a coding agent.</p>

        <DialogFooter>
          <Button variant="ghost" @click="submitPanelOpen = false">Cancel</Button>
          <Button variant="outline" class="gap-1.5" @click="copyLocalReview">
            <Copy class="h-3.5 w-3.5" /> Copy as markdown
          </Button>
          <Button v-if="commands.length" :disabled="submitLoading || !commandName" @click="sendLocalReview">
            {{ submitLoading ? 'Sending…' : `Send to ${commandName}` }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <!-- ── Submit review panel ────────────────────────────────────────────── -->
    <Dialog v-else :open="submitPanelOpen" @update:open="submitPanelOpen = $event">
      <DialogContent class="max-w-md max-h-[calc(100vh-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] gap-0 p-0">
        <DialogHeader class="p-6 pb-4">
          <DialogTitle>Submit review</DialogTitle>
        </DialogHeader>
        <div class="flex min-h-0 flex-col gap-4 overflow-y-auto px-6 pb-4">
          <VerdictPicker v-model="verdict" name="verdict" label="Review verdict" :own-pr="isOwnPr" :disabled="!!pendingReview?.in_flight_review" class="mt-2" />

          <Textarea
            v-model="reviewBody"
            :disabled="!!pendingReview?.in_flight_review"
            placeholder="Leave a comment (optional)…"
            rows="4"
            class="text-sm resize-none"
            aria-label="Review body"
          />
          <p v-if="pendingReview?.in_flight_review" class="-mt-2 text-xs text-muted-foreground">An earlier submit may have reached GitHub; submit again to settle it.</p>

          <SubmoduleReviewChoices v-model:choices="submoduleChoices" :drafts="submoduleDrafts" @retry="loadSubmoduleDrafts(true)" />
          <p v-if="submoduleDraftsLoading" class="text-xs text-muted-foreground">Checking the comments on submodule files…</p>
          <div v-else-if="submoduleDraftsError" role="alert" class="flex items-center gap-2 text-xs text-destructive">
            <span class="min-w-0 flex-1">Couldn't check where the comments on submodule files go: {{ submoduleDraftsError }}</span>
            <Button variant="outline" size="xs" class="shrink-0" @click="loadSubmoduleDrafts(true)">Retry</Button>
          </div>

          <div v-if="dialog.comments.length" class="flex min-w-0 flex-col gap-1">
            <p class="text-xs font-medium text-muted-foreground">
              {{ dialog.comments.length }} pending comment{{ dialog.comments.length === 1 ? '' : 's' }}
              <span v-if="dialog.staleSha"> · will be posted on earlier commit {{ dialog.staleSha }}</span>
            </p>
            <ul class="rounded-md border border-border text-xs">
              <li
                v-for="(c, i) in dialog.comments"
                :key="i"
                class="flex flex-col gap-0.5 border-b border-border px-2 py-1.5 last:border-b-0"
              >
                <span class="truncate font-mono text-muted-foreground">
                  {{ c.path }}<template v-if="c.line">:{{ c.start_line ? `${c.start_line}–` : '' }}{{ c.line }}</template>
                  <template v-if="c.pointer"> (submodule pointer)</template>
                  <template v-if="c.submodule"> · submodule {{ c.submodule }}</template>
                  <span v-if="!changedKeys.has(draftKey(c))" class="text-warning">· file no longer in this PR</span>
                </span>
                <span class="whitespace-pre-wrap break-words">{{ c.body }}</span>
              </li>
            </ul>
          </div>
        </div>

        <DialogFooter class="border-t border-border px-6 py-4">
          <p v-if="submitBlocked && !submoduleDraftsLoading && !submoduleDraftsError" class="min-w-0 flex-1 self-center text-xs text-muted-foreground">{{ submitBlocked }}</p>
          <Button variant="ghost" @click="submitPanelOpen = false">Cancel</Button>
          <Button :disabled="!canSubmit" @click="handleSubmitReview">
            {{ submitLoading ? 'Submitting…' : 'Submit review' }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <!-- ── Discard confirmation ───────────────────────────────────────────── -->
    <Dialog :open="discardDialogOpen" @update:open="discardDialogOpen = $event">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Discard pending review?</DialogTitle>
        </DialogHeader>
        <p class="text-sm text-muted-foreground">
          <template v-if="dialog.comments.length">
            This will delete all {{ dialog.comments.length }} pending
            comment{{ dialog.comments.length !== 1 ? 's' : '' }} and cannot be undone.
          </template>
          <template v-else>This will delete what an unsettled earlier submit left pending on GitHub and cannot be undone.</template>
        </p>
        <DialogFooter>
          <Button variant="ghost" @click="discardDialogOpen = false">Keep review</Button>
          <Button variant="destructive" :disabled="discardLoading" @click="handleDiscardReview">
            {{ discardLoading ? 'Discarding…' : 'Discard review' }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
/* The cover slides off to the right behind a bar of light, so the diff under it never moves or repaints. */
.diff-wipe {
  animation: diff-wipe var(--transition-duration-show) var(--ease-out) both;
}
.diff-wipe::before {
  content: "";
  position: absolute;
  inset-block: 0;
  left: -3px;
  width: 3px;
  background: linear-gradient(var(--color-wow-1), var(--color-wow-2), var(--color-wow-3));
  box-shadow: 0 0 2rem 0.5rem color-mix(in oklab, var(--color-wow-2) 60%, transparent);
}
@keyframes diff-wipe {
  to { translate: 100% 0; }
}

.send-off {
  filter: drop-shadow(0 0 0.75rem var(--color-wow-2));
  animation: send-off 900ms cubic-bezier(0.5, 0, 0.8, 0.5) both;
}
@keyframes send-off {
  0% { opacity: 0; scale: 0.4; translate: -50% -50%; }
  20% { opacity: 1; scale: 1.8; translate: calc(-50% - 1rem) calc(-50% + 1rem); }
  100% { opacity: 0; scale: 0.6; translate: calc(-50% + 45vw) calc(-50% - 60vh); }
}
</style>
