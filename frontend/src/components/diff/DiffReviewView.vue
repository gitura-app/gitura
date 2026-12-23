<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { onMounted, computed, nextTick, provide, ref, watch, watchEffect } from 'vue'
import { PageState } from '@/components/layout'
import { SWAP } from '@/components/motion/motion'
import DiffFileSidebar from './DiffFileSidebar.vue'
import DiffReviewPanel from './DiffReviewPanel.vue'
import DiffReviewToolbar from './DiffReviewToolbar.vue'
import ReviewSubmitDialogs, { useReviewSubmit } from './ReviewSubmitDialogs.vue'
import type { DraftActions } from './DiffDraftComment.vue'
import { useDiffReview } from '@/composables/useDiffReview'
import { useReviewTarget } from '@/composables/useReviewTarget'
import { useViewedMarks } from '@/composables/useViewedMarks'
import { useViewShortcuts } from '@/composables/useViewShortcuts'
import { useReviewTabs } from '@/composables/useReviewTabs'
import { useKeybindings } from '@/composables/useKeybindings'
import type * as model from '@/types/model'
import type { LineSelection, UnsentComments } from '@/lib/diff/diffLayout'
import { toast } from 'vue-sonner'
import { until, useLocalStorage } from '@vueuse/core'
import PaneResizer from '@/components/shell/PaneResizer.vue'
import { usePaneWidth } from '@/composables/usePaneWidth'
import { useMobile, usePaneBack } from '@/composables/useMobile'
import { openExternal } from '@/lib/platform/openExternal'
import { draftFileKey, fileKey, isPointer, repoOf } from '@/lib/diff/fileTree'
import { prLabel } from '@/lib/diff/submodules'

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
  /** Files and lines a guided review points at: the first opens on load, and its lines are highlighted. */
  focus?: model.GuideFocus[]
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
  /** The backend answered that this local review session is closed. */
  (e: 'closed', session: number): void
}>()

const target = useReviewTarget()
/** Reviewing a local working tree: comments go to a command or the clipboard instead of GitHub. */
const local = 'local' in target()
const review = useDiffReview(target, (session) => emit('closed', session))
const {
  files,
  visibleFiles,
  startFile,
  unviewedCount,
  viewedError,
  loadViewed,
  hideViewed,
  hideTests,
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
  addDraftComment,
  postImmediateComment,
  discardPendingReview,
  loadPendingReview,
  draftIndex,
  updateDraftComment,
  deleteDraftComment,
  draftsSettled,
  leftBehind,
} = review
const viewed = useViewedMarks(review)
const { justViewed, markViewed, toggleShownViewed } = viewed

watchEffect(() => {
  tabBadges.files = unviewedCount.value
})

const shownRepo = computed(() => (shownFile.value ? repoOf(shownFile.value) : ''))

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
  if (local || !settled.value || reloading.value || filesLoading.value || filesError.value || diffError.value) return ''
  return files.value.length && !currentDiff.value ? '' : diffPin.value.headSha
})
// Review threads are on the PR's own files by path; a submodule file sharing their path has none.
// The synced pending review's comments show as its drafts instead.
const threadsForFile = computed(() => {
  const pendingId = pendingReview.value?.review_id
  const shown = props.threads.filter((t) => shownFile.value && !shownRepo.value && t.path === shownFile.value.filename)
  if (!pendingId) return shown
  return shown.map((t) => ({ ...t, comments: t.comments.filter((c) => c.review_id !== pendingId) })).filter((t) => t.comments.length)
})
const draftsForFile = computed(() => {
  const key = shownFile.value && fileKey(shownFile.value)
  return (pendingReview.value?.comments ?? []).filter((c) => draftFileKey(c) === key)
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
usePaneBack(() => props.active && diffOpen.value, 'Back to files', () => (diffOpen.value = false), 'files')
function openFile(key: string): void {
  diffOpen.value = true
  void selectFile(key)
}

const draftsStale = computed(() => {
  const pinned = pendingReview.value?.head_sha
  return !!pinned && !!props.headSha && pinned !== props.headSha
})
// Only drafts on the PR's own files are pinned to its head; a submodule's are placed by their range.
const shownDraftsStale = computed(() => draftsStale.value && !shownRepo.value)

const submit = useReviewSubmit(review, {
  target,
  // The diff on screen may still be an earlier head's, when loading the new one failed.
  headSha: () => (files.value.length ? diffPin.value.headSha : props.headSha),
  draftsStale,
  firstSync: () => firstSync,
  events: {
    submitting: (token) => emit('submitting', token),
    sent: (token, drafts) => emit('sent', token, drafts),
    ran: () => emit('ran'),
    threadsChanged: () => emit('threads-changed'),
  },
})
const { pendingCount, canDiscard } = submit

// Provide pending-review state to deep descendants (e.g. InlineCommentForm)
provide('hasPendingReview', computed(() => pendingReview.value?.has_pending ?? false))
provide('localReview', local)
async function editDraft(draft: model.DraftCommentDTO, base: string, next: string): Promise<void> {
  await updateDraftComment(draft, base, next)
  emit('draft-edited', { ...draft, body: base }, { ...draft, body: next })
}
provide<DraftActions>('draftActions', { indexOf: draftIndex, update: editDraft, remove: deleteDraftComment, ran: () => emit('ran') })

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
      await addDraftComment(comment)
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
    if (leftBehind(err)) return false
    const message = errorMessage(err)
    const moved = message.includes('conflict:') && !!comment.head_sha && comment.head_sha !== props.headSha
    toast.error(moved ? 'The code changed since this comment was placed. Your text is kept: place the comment again on the current diff.' : 'Could not post the comment: ' + message)
    return false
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
const panel = ref<InstanceType<typeof DiffReviewPanel> | null>(null)
const fileView = computed(() => panel.value?.fileView ?? null)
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
useViewShortcuts(() => props.active, () => ({
  [bindings.value.nextFile]: nextFile,
  [bindings.value.prevFile]: prevFile,
  [bindings.value.nextChange]: () => jumpChange(1),
  [bindings.value.prevChange]: () => jumpChange(-1),
  [bindings.value.toggleViewed]: toggleShownViewed,
}))

// ── Exposed interface for parent ──────────────────────────────────────────
const sending = computed(() => submit.sending.value || [...props.unsentComments.values()].some((c) => c.sending))
/**
 * Settles once no draft write, no comment box and no review is on its way. A box posting now keeps its sending mark until
 * GitHub answers, then reports it sent or keeps it unsent, so a switch counted after this loses neither.
 */
async function commentsSettled(): Promise<void> {
  for (;;) {
    await draftsSettled()
    if (!sending.value) return
    await until(sending).toBe(false)
  }
}

/**
 * What closing the page loses: comment forms holding text that isn't in the review yet, and a local review's pending
 * drafts, which end with its session. The backend keeps a PR's.
 */
function unsentCount(): number {
  fileView.value?.stash()
  return (local ? pendingCount.value : 0) + [...props.unsentComments.values()].filter((c) => !c.sending).length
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
    <DiffReviewToolbar
      v-model:file-list-open="fileListOpen"
      :review="review"
      :viewed="viewed"
      :active="active"
      :local="local"
      :show-threads="showThreads"
      :unsent-comments="unsentComments"
      :toolbar-target="toolbarTarget"
      :list-header-in-toolbar="listHeaderInToolbar"
      :sidebar-width="sidebarWidth"
      :diff-open="diffOpen"
      :pending-count="pendingCount"
      :can-discard="canDiscard"
      @update:show-threads="(v: boolean) => emit('update:showThreads', v)"
      @comment-on-file="fileView?.commentOnFile()"
      @discard="submit.openDiscardDialog"
      @submit="local ? submit.openLocalPanel() : submit.openSubmitPanel()"
    />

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
          <DiffReviewPanel
            ref="panel"
            :class="!diffOpen && 'max-md:hidden'"
            :review="review"
            :active="active"
            :local="local"
            :threads="threadsForFile"
            :drafts="draftsForFile"
            :drafts-stale="shownDraftsStale"
            :show-threads="showThreads"
            :unsent-comments="unsentComments"
            :head-sha="diffPin.headSha"
            :submodule-range="diffPin.range"
            :focus="shownFocus"
            :post-comment="postComment"
            @resolve="emit('resolve', $event)"
            @unresolve="emit('unresolve', $event)"
            @reply-sent="emit('reply-sent', $event)"
            @ran="emit('ran')"
          />
        </div>
      </Transition>
    </div>

    <ReviewSubmitDialogs :state="submit" :local="local" :is-own-pr="isOwnPr" :changed-keys="changedKeys" />
  </div>
</template>
