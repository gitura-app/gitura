<script setup lang="ts">
import { computed, h, nextTick, onMounted, provide, ref, watch } from 'vue'
import { PageState } from '@/components/layout'
import { FileSymlink, Plus } from '@lucide/vue'
import { describePathChange } from '@/lib/diff/pathChange'
import DiffPane from './DiffPane.vue'
import DiffInlineThread from './DiffInlineThread.vue'
import InlineCommentForm from './InlineCommentForm.vue'
import DiffDraftComment from './DiffDraftComment.vue'
import DiffUnplacedComments from './DiffUnplacedComments.vue'
import GlideList from '@/components/motion/GlideList.vue'
import { ROW_GLIDE } from '@/components/motion/motion'
import type * as model from '@/types/model'
import { langFromPath } from '@/lib/diff/highlight'
import { fileKey } from '@/lib/diff/fileTree'
import { scrollToNext } from '@/lib/scrollJump'
import { useMobile } from '@/composables/useMobile'
import { FILE_TARGET, useCommentForm } from '@/composables/useCommentForm'
import { useDiffScrollSync } from '@/composables/useDiffScrollSync'
import { unifyLayout } from './unifiedLayout'
import { anchorKey, buildSplitLayout, diffLineKeys, type BlockKind, type LineSelection, type Side, type UnsentComments } from '@/lib/diff/diffLayout'

const props = defineProps<{
  file: model.PRFileDTO
  diff: model.ParsedDiffDTO | null
  commentable?: boolean
  /** Review threads on this file. */
  threads: model.CommentThreadDTO[]
  /** Unsubmitted review comments on this file. */
  drafts: model.DraftCommentDTO[]
  /** Drafts were written against an older head, so their line numbers don't match this diff. */
  draftsStale?: boolean
  showThreads: boolean
  wrapLines: boolean
  /** Holds half-written comments per file so switching files doesn't lose them. */
  unsentComments: UnsentComments
  /** Saves a new comment as a draft or posts it now; resolves false on failure. */
  postComment: (comment: model.DraftCommentDTO, mode: 'draft' | 'immediate') => Promise<boolean>
  /** The head shown now; a comment form keeps the one it was opened on. */
  headSha?: string
  /** The range of the submodule holding the file, shown now; pinned like headSha. */
  submoduleRange?: string
  /** Lines a guided review points at; highlighted and scrolled to. */
  focus?: LineSelection | null
}>()

const emit = defineEmits<{
  (e: 'resolve', rootId: number): void
  (e: 'unresolve', rootId: number): void
  (e: 'reply-sent', comment: model.ReviewCommentDTO): void
  (e: 'ran'): void
}>()

const language = computed(() => langFromPath(props.file.filename))
const pathChange = computed(() =>
  props.file.previous_filename ? describePathChange(props.file.previous_filename, props.file.filename) : null,
)
const pathChangeTitle = computed(() => {
  const kind = props.file.status === 'copied' ? 'copied' : pathChange.value?.kind ?? ''
  return kind.charAt(0).toUpperCase() + kind.slice(1)
})
// Drops the joining slash next to an empty changed part (e.g. a file moved into a new folder).
const tail = (middle: string, suffix: string) => (middle ? suffix : suffix.replace(/^\//, ''))
const binary = computed(() => props.file.is_binary || !!props.diff?.is_binary)
// Moved without changes, the diff area explains the rename itself.
const renamedWithChanges = computed(() => !!pathChange.value && !binary.value && hunks.value.length > 0)
// Two panes side by side don't fit a phone, which lists both sides in one.
const mobile = useMobile()
const mode = computed(() =>
  props.file.status === 'added' ? 'right' : props.file.status === 'removed' ? 'left' : mobile.value ? 'unified' : 'split',
)
const sides = computed<Side[]>(() => (mode.value === 'split' ? ['LEFT', 'RIGHT'] : mode.value === 'left' ? ['LEFT'] : ['RIGHT']))
const hunks = computed(() => props.diff?.hunks ?? [])
const lineKeys = computed(() => diffLineKeys(hunks.value))
const layout = computed(() => buildSplitLayout(hunks.value))
const unified = computed(() => (mode.value === 'unified' ? unifyLayout(layout.value) : null))
const blockKinds = computed<BlockKind[]>(() => layout.value.blocks.map((b) => b.kind))

const threadKey = (t: model.CommentThreadDTO) => anchorKey(t.side === 'LEFT' ? 'LEFT' : 'RIGHT', t.line)
const draftKey = (d: model.DraftCommentDTO) => anchorKey(d.side === 'LEFT' ? 'LEFT' : 'RIGHT', d.line)

const visibleThreads = computed(() => (props.showThreads ? props.threads : []))
// A thread with no line, outdated or not, is on the whole file.
const fileThreads = computed(() => visibleThreads.value.filter((t) => !t.line))
const placedThreads = computed(() =>
  visibleThreads.value.filter((t) => !t.outdated && lineKeys.value.has(threadKey(t))),
)
const unplacedThreads = computed(() => visibleThreads.value.filter((t) => t.line && !placedThreads.value.includes(t)))
const unplacedOpen = ref(true)

// A reply shows in its thread; one whose thread isn't rendered shows on the file instead.
// Without hunks, only the file's own threads render.
const renderedThreads = computed(() => (!binary.value && hunks.value.length ? visibleThreads.value : fileThreads.value))
const shownThreadIds = computed(() => new Set(renderedThreads.value.map((t) => t.node_id)))
provide('replyDrafts', (threadId: string) => props.drafts.filter((d) => d.thread_id === threadId))
// Keyed by line, not by position in the review: removing one draft must not re-key the others.
const indexedDrafts = computed(() => {
  const perLine = new Map<string, number>()
  return props.drafts.filter((d) => !d.thread_id || !shownThreadIds.value.has(d.thread_id)).map((draft) => {
    const at = draftKey(draft)
    const n = perLine.get(at) ?? 0
    perLine.set(at, n + 1)
    return { draft, key: `draft:${at}:${n}` }
  })
})
// No line numbers to go stale, so these show even when the drafts were written on an older commit.
const fileDrafts = computed(() => indexedDrafts.value.filter((d) => !d.draft.line))
provide('draftsStale', computed(() => !!props.draftsStale))
// A draft pinned to another submodule range has line numbers from that range's diff, not this one.
const otherRange = (d: model.DraftCommentDTO) => !!d.range && d.range !== props.submoduleRange
const placedDrafts = computed(() =>
  props.draftsStale ? [] : indexedDrafts.value.filter((d) => !otherRange(d.draft) && lineKeys.value.has(draftKey(d.draft))),
)
const unplacedDrafts = computed(() =>
  indexedDrafts.value.filter((d) => !placedDrafts.value.includes(d) && !fileDrafts.value.includes(d)),
)
// Replies to these show inside their thread in the strip, so they aren't in unplacedDrafts.
const unplacedReplies = computed(() => {
  const ids = new Set(unplacedThreads.value.map((t) => t.node_id))
  return props.drafts.filter((d) => d.thread_id && ids.has(d.thread_id)).length
})
const unplacedSettled = computed(() => !unplacedDrafts.value.length && !unplacedReplies.value && unplacedThreads.value.every((t) => t.resolved))
watch([() => fileKey(props.file), unplacedSettled], () => (unplacedOpen.value = !unplacedSettled.value), { immediate: true })
watch(unplacedReplies, (n, was) => { if (n > was) unplacedOpen.value = true })

const { form, fileForm, formDraft, sending, selection, onPress, onHover, onActivate, submitComment, commentOnFile, stash } =
  useCommentForm(props, hunks, (at) => visibleThreads.value.filter((t) => threadKey(t) === at).length)

// ── Inline rows ────────────────────────────────────────────────────────────

type Inline =
  | { type: 'thread'; key: string; thread: model.CommentThreadDTO }
  | { type: 'draft'; key: string; draft: model.DraftCommentDTO }
  | { type: 'form'; key: string }

const FILE_KEY = 'file'
const inlineByKey = computed(() => {
  const m = new Map<string, Inline[]>()
  const add = (key: string, row: Inline) => {
    const rows = m.get(key)
    if (rows) rows.push(row)
    else m.set(key, [row])
  }
  for (const t of placedThreads.value) add(threadKey(t), { type: 'thread', key: `thread:${t.root_id}`, thread: t })
  for (const d of placedDrafts.value) add(draftKey(d.draft), { type: 'draft', key: d.key, draft: d.draft })
  for (const t of fileThreads.value) add(FILE_KEY, { type: 'thread', key: `thread:${t.root_id}`, thread: t })
  for (const d of fileDrafts.value) add(FILE_KEY, { type: 'draft', key: d.key, draft: d.draft })
  if (fileForm.value) add(FILE_KEY, { type: 'form', key: 'form' })
  if (form.value?.line) add(anchorKey(form.value.side, form.value.line), { type: 'form', key: 'form' })
  return m
})
// A line keeps its inline container once it had a row, so the last row has somewhere to animate out of.
const usedAnchors = new Set<string>()
const inlineKeys = computed(() => {
  for (const key of inlineByKey.value.keys()) usedAnchors.add(key)
  return new Set(usedAnchors)
})
// Rows the file opens with don't animate, later ones do. Not a ref: flipping it must not re-render the panes.
let settled = false
onMounted(() => { settled = true })
// Threads and drafts that arrive after the file opened wear the glow border for one turn. Not reactive, like `settled`.
const rowKeys = () => new Set([...props.threads.map((t) => `thread:${t.root_id}`), ...indexedDrafts.value.map((d) => d.key)])
let opened = rowKeys()
watch(() => fileKey(props.file), () => (opened = rowKeys()))
const freshGlow = (key: string) => ({ 'wow-glow fresh-glow': !opened.has(key) })
const NO_ROWS: Inline[] = []
const fileRows = computed(() => inlineByKey.value.get(FILE_KEY) ?? NO_ROWS)
const rewrapped = ref(0)
watch(() => props.wrapLines, () => rewrapped.value++)
const rowKey = (row: Inline) => row.key

const { scrollEls, contentEl, master, setScrollEl, setGutterEl, gutterW, gutterH, onScroll, onGlide, onWheel, connectors } =
  useDiffScrollSync(layout, mode, inlineKeys, () => fileKey(props.file))

/**
 * Scrolls the next (or previous) change block, or with `last` the last one, a quarter down the leading pane, or the
 * other pane when the leading one can't get there (it fits); false when there's none that way.
 */
function jumpChange(dir: 1 | -1, last = false): boolean {
  const order: Side[] = mode.value === 'split' ? [master.value, master.value === 'LEFT' ? 'RIGHT' : 'LEFT'] : sides.value
  return order.some((side) => {
    const el = scrollEls[side].value
    const rows = contentEl(side)?.children
    if (!el || !rows) return false
    const starts = unified.value?.blockStarts ?? layout.value.blocks.map((b) => b[side === 'LEFT' ? 'left' : 'right'][0].item)
    const tops = starts.map((item) => (rows[item] as HTMLElement | undefined)?.offsetTop ?? 0)
    return scrollToNext(el, last ? tops.slice(-1) : tops, dir, el.clientHeight / 4)
  })
}
/** Scrolls the focused lines a quarter down their pane. */
function scrollToFocus(): void {
  const el = props.focus && scrollEls[unified.value ? 'RIGHT' : props.focus.side].value
  const row = el?.querySelector<HTMLElement>('[data-focus-line]')
  if (el && row) el.scrollTop = Math.max(0, row.offsetTop - el.clientHeight / 4)
}
watch([() => props.focus, layout], () => void nextTick(scrollToFocus), { immediate: true, flush: 'post' })

/** Focuses the head pane, so arrow, page and vim keys scroll the diff. */
function focus(): void {
  scrollEls[sides.value[sides.value.length - 1]].value?.focus({ preventScroll: true })
}
defineExpose({ jumpChange, focus, commentOnFile, stash })

// Its own render scope: the connectors follow every scroll and resize, and must not re-render the panes with them.
const Connectors = () => h('svg', { class: 'absolute inset-0 overflow-visible', width: gutterW.value, height: gutterH.value },
  connectors.value.map((c, i) => h('path', { key: i, d: c.d, class: c.cls, 'stroke-width': 1 })))

</script>

<template>
  <div class="flex min-h-0 flex-col overflow-hidden">
    <!-- Notices from the review and the rename share one strip, shown only when one applies. -->
    <div v-if="$slots.notices || renamedWithChanges" class="flex shrink-0 flex-col gap-1 border-b border-border bg-muted/40 px-4 py-1.5 text-xs text-muted-foreground">
      <slot name="notices" />
      <p v-if="renamedWithChanges && pathChange" class="flex min-w-0 items-center gap-1.5" :title="`${file.previous_filename} → ${file.filename}`">
        <FileSymlink class="size-3.5 shrink-0" />
        <span class="truncate font-mono">
          <span class="font-sans">{{ pathChangeTitle }}</span> from
          {{ pathChange.prefix }}<mark v-if="pathChange.from" class="rounded-sm bg-diff-del-bg/20 px-0.5 text-diff-del">{{ pathChange.from }}</mark>{{ tail(pathChange.from, pathChange.suffix) }}
        </span>
      </p>
    </div>

    <Transition v-bind="ROW_GLIDE">
      <div v-if="fileRows.length" class="grid max-h-[40%] shrink-0 bg-muted/20 shadow-[inset_0_-1px_0_var(--color-border)]">
        <div class="min-h-0 overflow-y-auto">
          <div class="py-1">
            <p class="px-4 pt-1 text-xs text-muted-foreground">On this file</p>
            <GlideList v-slot="{ item: row }" :items="fileRows" :item-key="rowKey" :appear="settled">
              <div class="grid">
                <div class="min-h-0 min-w-0">
                  <DiffInlineThread
                    v-if="row.type === 'thread'"
                    :thread="row.thread"
                    :language="language"
                    :class="freshGlow(row.key)"
                    @resolve="emit('resolve', $event)"
                    @unresolve="emit('unresolve', $event)"
                    @reply-sent="emit('reply-sent', $event)"
                    @ran="emit('ran')"
                  />
                  <DiffDraftComment v-else-if="row.type === 'draft'" :draft="row.draft" :class="freshGlow(row.key)" />
                  <div v-else class="px-3 py-2 wow-pop origin-top-right">
                    <InlineCommentForm
                      :draft="formDraft"
                      :target="{ path: file.filename, side: FILE_TARGET.side, line: 0 }"
                      :post="submitComment"
                      :sending="sending"
                      @cancel="form = null"
                    />
                  </div>
                </div>
              </div>
            </GlideList>
          </div>
        </div>
      </div>
    </Transition>

    <PageState v-if="binary">Binary file — diff not available</PageState>

    <div v-else-if="pathChange && diff && hunks.length === 0" class="flex flex-1 items-center justify-center p-6">
      <div class="w-full max-w-2xl rounded-lg border border-border bg-muted/30 p-5">
        <div class="flex items-center gap-3">
          <span class="flex size-9 shrink-0 items-center justify-center rounded-full bg-info-bg/15 text-info">
            <FileSymlink class="size-4.5" />
          </span>
          <div>
            <p class="text-sm font-semibold">{{ pathChangeTitle }} without changes</p>
            <p class="text-xs text-muted-foreground">The content is identical; only the path changed.</p>
          </div>
        </div>
        <dl class="mt-4 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 font-mono text-xs">
          <dt class="text-muted-foreground">from</dt>
          <dd class="break-all text-muted-foreground">
            {{ pathChange.prefix }}<mark v-if="pathChange.from" class="rounded-sm bg-diff-del-bg/20 px-0.5 text-diff-del">{{ pathChange.from }}</mark>{{ tail(pathChange.from, pathChange.suffix) }}
          </dd>
          <dt class="text-muted-foreground">to</dt>
          <dd class="break-all">
            {{ pathChange.prefix }}<mark v-if="pathChange.to" class="rounded-sm bg-diff-add-bg/20 px-0.5 text-diff-add">{{ pathChange.to }}</mark>{{ tail(pathChange.to, pathChange.suffix) }}
          </dd>
        </dl>
      </div>
    </div>

    <PageState v-else-if="!diff || hunks.length === 0">{{ diff ? 'No textual changes' : 'No diff available' }}</PageState>

    <template v-else>
      <Transition v-bind="ROW_GLIDE">
        <DiffUnplacedComments
          v-if="unplacedThreads.length || unplacedDrafts.length"
          v-model:open="unplacedOpen"
          :threads="unplacedThreads"
          :drafts="unplacedDrafts"
          :pending-replies="unplacedReplies"
          :drafts-stale="draftsStale"
          :other-range="unplacedDrafts.some((d) => otherRange(d.draft))"
          :language="language"
          :appear="settled"
          :fresh-glow="freshGlow"
          @resolve="emit('resolve', $event)"
          @unresolve="emit('unresolve', $event)"
          @reply-sent="emit('reply-sent', $event)"
          @ran="emit('ran')"
        />
      </Transition>

      <div
        class="relative grid min-h-0 flex-1"
        :class="mode === 'split'
          ? 'grid-cols-[minmax(0,1fr)_2.5rem_minmax(0,1fr)] grid-rows-[auto_minmax(0,1fr)]'
          : 'grid-cols-1 grid-rows-[minmax(0,1fr)]'"
      >
        <!-- Every line re-wraps at once, so the new layout fades in from behind a cover instead of being mounted twice. -->
        <div
          v-if="rewrapped"
          :key="rewrapped"
          class="pointer-events-none absolute inset-0 z-[2] bg-background animate-out fade-out-0"
          @animationend="rewrapped = 0"
        />
        <template v-if="mode === 'split'">
          <span class="truncate border-b border-border px-3 py-1 font-mono text-[0.6875rem] text-muted-foreground">
            Base
          </span>
          <span class="border-b border-border bg-muted/30" />
          <span class="truncate border-b border-border px-3 py-1 font-mono text-[0.6875rem] text-muted-foreground">
            Head
          </span>
        </template>

        <template v-for="(side, si) in sides" :key="side">
          <div
            v-if="si === 1"
            :ref="setGutterEl"
            aria-hidden="true"
            class="relative overflow-hidden bg-muted/30"
          >
            <Connectors />
          </div>
          <div
            :ref="(el) => setScrollEl(side, el)"
            :data-vim-scroll="side === sides[sides.length - 1] || undefined"
            :tabindex="side === sides[sides.length - 1] ? -1 : undefined"
            class="@container min-h-0 overflow-y-auto"
            :class="[
              wrapLines ? 'overflow-x-hidden' : 'overflow-x-auto',
              mode === 'split' && side === 'LEFT' ? 'border-r border-border/60 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden' : '',
            ]"
            @scroll.passive="onScroll(side)"
            @transitionrun="onGlide(side, $event)"
            @transitionend="onGlide(side, $event)"
            @transitioncancel="onGlide(side, $event)"
            @wheel.passive="onWheel(side, $event)"
            @touchstart.passive="master = side"
            @pointerdown="master = side"
            @keydown="master = side"
            @focusin="master = side"
          >
            <DiffPane
              :side="side"
              :items="unified?.items ?? (side === 'LEFT' ? layout.left : layout.right)"
              :block-kinds="blockKinds"
              :split="mode === 'split'"
              :language="language"
              :commentable="commentable"
              :selection="selection"
              :focus="props.focus"
              :inline-keys="inlineKeys"
              :wrap="wrapLines"
              @press="(hunk, line, shift, at) => onPress(at, hunk, line, shift)"
              @hover="(hunk, line, at) => onHover(at, hunk, line)"
              @activate="(hunk, line, shift, at) => onActivate(at, hunk, line, shift)"
            >
              <template #inline="{ no, side: at }">
                <GlideList
                  v-slot="{ item: row }"
                  :items="inlineByKey.get(anchorKey(at, no)) ?? NO_ROWS"
                  :item-key="rowKey"
                  :appear="settled"
                >
                  <div class="grid">
                    <div class="min-h-0 min-w-0">
                      <DiffInlineThread
                        v-if="row.type === 'thread'"
                        :thread="row.thread"
                        :language="language"
                        :class="freshGlow(row.key)"
                        @resolve="emit('resolve', $event)"
                        @unresolve="emit('unresolve', $event)"
                        @reply-sent="emit('reply-sent', $event)"
                        @ran="emit('ran')"
                      />
                      <DiffDraftComment v-else-if="row.type === 'draft'" :draft="row.draft" :class="freshGlow(row.key)" />
                      <!-- The form springs out of the line number it was opened from; clipped, so its overshoot never widens the pane. -->
                      <div v-else-if="form" class="relative overflow-clip px-3 py-2">
                        <span
                          aria-hidden="true"
                          class="gutter-pop pointer-events-none absolute top-0 z-[2] flex size-5 items-center justify-center rounded-full bg-wow-1 text-background wow-ring"
                          :class="mode === 'split' && side === 'LEFT' ? 'right-3.5' : 'left-3.5'"
                        >
                          <Plus class="size-3.5" />
                        </span>
                        <div class="wow-pop" :class="mode === 'split' && side === 'LEFT' ? 'origin-top-right' : 'origin-top-left'">
                          <InlineCommentForm
                            :draft="formDraft"
                            :target="{ path: file.filename, side: form.side, line: form.line, startLine: form.startLine }"
                            :post="submitComment"
                            :sending="sending"
                            @cancel="form = null"
                          />
                        </div>
                      </div>
                    </div>
                  </div>
                </GlideList>
              </template>
            </DiffPane>
          </div>
        </template>
      </div>
    </template>
  </div>
</template>

<style scoped>
.gutter-pop {
  animation: gutter-pop var(--transition-duration-show) var(--ease-spring) both;
}
@keyframes gutter-pop {
  from { scale: 0; }
  60% { opacity: 1; }
  to { opacity: 0; }
}

/* wow-glow spins for as long as it is worn; a fresh comment takes one turn and fades. Inset, because a thread clips at its border.
   Deep, so it reaches the threads DiffUnplacedComments renders. */
:deep(.fresh-glow)::before {
  inset: 0;
  padding: 2px;
  animation: wow-spin 1.6s linear, fresh-glow 1.6s var(--ease-out) forwards;
}
@keyframes fresh-glow {
  60% { opacity: 1; }
  to { opacity: 0; }
}
</style>
