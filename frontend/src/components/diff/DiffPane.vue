<script setup lang="ts">
import { computed } from 'vue'
import { highlightLine, lineLanguages } from '@/lib/diff/highlight'
import { markRanges } from '@/lib/diff/inlineDiff'
import { anchorKey, type BlockKind, type LineSelection, type Side } from '@/lib/diff/diffLayout'
import type { UnifiedItem } from './unifiedLayout'

const props = defineProps<{
  /** The side of every line, except in a unified pane, whose lines carry their own. */
  side: Side
  items: UnifiedItem[]
  /** Kind of each change block, indexed by a line's `block`. */
  blockKinds: BlockKind[]
  /** A split pane sits next to the connector gutter; a single pane is a whole added or removed file. */
  split: boolean
  language: string
  commentable?: boolean
  selection?: LineSelection | null
  /** Lines a guided review points the reviewer at. */
  focus?: LineSelection | null
  /** Anchor keys that have inline rows (threads, drafts, comment form) under their line. */
  inlineKeys: Set<string>
  /** Wrap long lines; otherwise the pane scrolls sideways. */
  wrap: boolean
}>()

const emit = defineEmits<{
  /** Mouse press on a line number; starts a drag, or extends the open range with Shift. */
  (e: 'press', hunk: number, line: number, shift: boolean, side: Side): void
  (e: 'hover', hunk: number, line: number, side: Side): void
  /** Keyboard or assistive-tech activation of a line number. */
  (e: 'activate', hunk: number, line: number, shift: boolean, side: Side): void
}>()

defineSlots<{ inline(props: { no: number; side: Side }): unknown }>()

// Lines between two gaps are one contiguous slice of the file, which mixed-language files need.
const html = computed(() => {
  const out = props.items.map(() => '')
  const carry = {}
  let run: number[] = []
  const flush = () => {
    const lines = run.map((i) => props.items[i] as Line)
    const contents = lines.map((l) => l.content)
    const langs = lineLanguages(contents, props.language, carry)
    run.forEach((i, k) => (out[i] = markRanges(highlightLine(contents[k], langs[k]), lines[k].changes, CHANGE_MARK)))
    run = []
  }
  props.items.forEach((it, i) => {
    if (it.type === 'gap') flush()
    else if (it.type === 'line') run.push(i)
  })
  flush()
  return out
})

const LINE_BG: Record<BlockKind, string> = {
  added: 'bg-diff-add-bg/15',
  deleted: 'bg-diff-del-bg/15',
  modified: 'bg-info-bg/15',
}
// The selection bar sits on the line-number side of the row.
const SELECTED_BAR = {
  left: 'shadow-[inset_3px_0_0_var(--color-primary)]',
  right: 'shadow-[inset_-3px_0_0_var(--color-primary)]',
}
const FOCUS_BAR = {
  left: 'shadow-[inset_3px_0_0_var(--color-amber-500)]',
  right: 'shadow-[inset_-3px_0_0_var(--color-amber-500)]',
}
// Sticky line numbers need an opaque cell; the tint is repeated underneath the number.
const STICKY_TINT: Record<BlockKind, string> = {
  added: 'before:bg-diff-add-bg/15',
  deleted: 'before:bg-diff-del-bg/15',
  modified: 'before:bg-info-bg/15',
}
// Only modified blocks pair lines, so changed words always sit on a modified-tinted line.
const CHANGE_MARK = 'rounded-sm bg-info-bg/35 text-inherit'
const MARK_BG: Record<BlockKind, string> = {
  added: 'bg-diff-add-bg/70',
  deleted: 'bg-diff-del-bg/70',
  modified: 'bg-info-bg/70',
}

type Line = Extract<UnifiedItem, { type: 'line' }>
const sideOf = (item: Line): Side => item.side ?? props.side
const sideKind = (side: Side): BlockKind => (side === 'LEFT' ? 'deleted' : 'added')
// A unified pane colours a changed line by its own side, as a single pane does.
const kindOf = (item: Line): BlockKind | null =>
  item.side ? (item.block >= 0 ? sideKind(item.side) : null) : !props.split ? sideKind(props.side) : item.block >= 0 ? props.blockKinds[item.block] : null

function changeLabel(item: Line): string {
  if (!props.split && !item.side) return props.side === 'LEFT' ? ' (removed)' : ' (added)'
  const kind = kindOf(item)
  return kind ? ` (${kind})` : ''
}

const inRange = (s: LineSelection | null | undefined, side: Side, no: number) => !!s && s.side === side && no >= s.from && no <= s.to
const isSelected = (item: Line) => inRange(props.selection, sideOf(item), item.no)
const isFocused = (item: Line) => inRange(props.focus, sideOf(item), item.no)
const tint = (map: Record<BlockKind, string>, item: Line) => {
  const kind = kindOf(item)
  return kind ? map[kind] : ''
}
const hasInline = (side: Side, no: number | undefined) => !!no && props.inlineKeys.has(anchorKey(side, no))

// Line numbers sit against the connector gutter on both sides.
const numbersRight = computed(() => props.split && props.side === 'LEFT')
</script>

<template>
  <div class="relative font-mono text-xs leading-5" :class="wrap ? '' : 'w-max min-w-full'">
    <template v-for="(item, i) in items" :key="item.key">
      <div
        v-if="item.type === 'gap'"
        class="select-none border-y border-border/60 bg-muted/50 py-0.5 text-center text-[0.6875rem] text-muted-foreground"
        :class="wrap ? '' : 'sticky left-0 w-[100cqw]'"
      >
        ⋯ {{ item.hidden }} unchanged line{{ item.hidden === 1 ? '' : 's' }}
      </div>
      <div v-else-if="item.type === 'mark'" aria-hidden="true" class="h-px" :class="MARK_BG[blockKinds[item.block]]" />
      <div v-else>
        <div
          class="group/line flex"
          :class="[
            tint(LINE_BG, item),
            numbersRight ? 'flex-row-reverse' : '',
            isSelected(item) ? [SELECTED_BAR[numbersRight ? 'right' : 'left'], 'bg-primary/15!'] : '',
            !isSelected(item) && isFocused(item) ? FOCUS_BAR[numbersRight ? 'right' : 'left'] : '',
          ]"
          :data-focus-line="isFocused(item) ? item.no : undefined"
        >
          <button
            type="button"
            class="w-12 shrink-0 self-start select-none px-2 text-[0.6875rem] text-muted-foreground/80 tabular-nums"
            :class="[
              numbersRight ? 'text-left' : 'text-right',
              wrap ? '' : [
                'sticky z-[1] bg-background before:absolute before:inset-0 before:-z-10 before:content-[\'\']',
                numbersRight ? 'right-0' : 'left-0',
                isSelected(item)
                  ? ['before:bg-primary/15', SELECTED_BAR[numbersRight ? 'right' : 'left']]
                  : tint(STICKY_TINT, item),
                !isSelected(item) && isFocused(item) ? FOCUS_BAR[numbersRight ? 'right' : 'left'] : '',
              ],
              commentable ? 'cursor-pointer hover:bg-primary hover:text-primary-foreground' : 'cursor-default',
            ]"
            :tabindex="commentable ? 0 : -1"
            :aria-label="commentable ? `Comment on ${sideOf(item) === 'LEFT' ? 'old' : 'new'} line ${item.no}${changeLabel(item)}` : undefined"
            :title="commentable ? 'Click or drag to comment; Shift+click extends the range' : undefined"
            @mousedown.left="commentable && ($event.preventDefault(), emit('press', item.hunk, item.no, $event.shiftKey, sideOf(item)))"
            @mouseenter="commentable && emit('hover', item.hunk, item.no, sideOf(item))"
            @click="commentable && $event.detail === 0 && emit('activate', item.hunk, item.no, $event.shiftKey, sideOf(item))"
          >
            {{ item.no }}
          </button>
          <code class="min-w-0 flex-1 px-2" :class="wrap ? 'whitespace-pre-wrap break-words' : 'whitespace-pre'" v-html="html[i]" />
        </div>
        <div v-if="hasInline(sideOf(item), item.no)" class="font-sans" :class="wrap ? '' : 'sticky left-0 w-[100cqw]'">
          <slot name="inline" :no="item.no" :side="sideOf(item)" />
        </div>
        <div v-if="hasInline('LEFT', item.alt)" class="font-sans" :class="wrap ? '' : 'sticky left-0 w-[100cqw]'">
          <slot name="inline" :no="item.alt ?? 0" side="LEFT" />
        </div>
      </div>
    </template>
  </div>
</template>
