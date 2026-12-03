<script setup lang="ts">
import { computed } from 'vue'
import { highlightLine, lineLanguages } from '@/lib/highlight'
import { markRanges, pairChanges } from '@/lib/inlineDiff'

const props = defineProps<{
  diffHunk: string
  /** 1-based index of the non-header line to highlight (the changed line). */
  markedLine?: number
  /** hljs language id derived from the file extension (e.g. "typescript"). */
  language?: string
  tail?: number
}>()

interface DiffLine {
  prefix: string
  highlighted: string  // hljs-escaped HTML for the code portion
  kind: 'add' | 'remove' | 'context' | 'header'
  contentIndex: number
}

function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

const lines = computed<DiffLine[]>(() => {
  if (!props.diffHunk) return []
  const raws = props.diffHunk.split('\n')
  const codes = raws.filter((raw) => !raw.startsWith('@@')).map((raw) => raw.slice(1))
  const langs = lineLanguages(codes, props.language ?? 'plaintext')
  let contentIndex = 0

  const rows = raws.map((raw): DiffLine => {
    if (raw.startsWith('@@')) {
      return { prefix: '', highlighted: escapeHtml(raw), kind: 'header' as const, contentIndex: 0 }
    }
    const code = codes[contentIndex]
    const highlighted = highlightLine(code, langs[contentIndex])
    contentIndex++
    const prefix = raw[0] === '+' || raw[0] === '-' ? raw[0] : ' '
    const kind: DiffLine['kind'] = prefix === '+' ? 'add' : prefix === '-' ? 'remove' : 'context'
    return { prefix, highlighted, kind, contentIndex }
  })

  const changed = (k: number) => rows[k]?.kind === 'add' || rows[k]?.kind === 'remove'
  for (let i = 0; i < rows.length; i++) {
    if (!changed(i)) continue
    const dels: number[] = []
    const adds: number[] = []
    for (; changed(i); i++) (rows[i].kind === 'remove' ? dels : adds).push(i)
    const code = (k: number) => codes[rows[k].contentIndex - 1]
    const [delChanges, addChanges] = pairChanges(dels.map(code), adds.map(code))
    dels.forEach((k, j) => (rows[k].highlighted = markRanges(rows[k].highlighted, delChanges[j], REMOVED_MARK)))
    adds.forEach((k, j) => (rows[k].highlighted = markRanges(rows[k].highlighted, addChanges[j], ADDED_MARK)))
  }
  return rows
})

const REMOVED_MARK = 'bg-[#fdb8c0] dark:bg-red-500/45 text-inherit'
const ADDED_MARK = 'bg-[#acf2bd] dark:bg-green-500/40 text-inherit'

const visibleLines = computed(() => {
  if (props.tail === undefined) return lines.value
  const content = lines.value.filter((line) => line.kind !== 'header')
  return content.slice(Math.max(0, content.length - props.tail))
})
</script>

<template>
  <div aria-label="Diff context" class="rounded-md overflow-hidden border border-border text-xs font-mono">
    <pre class="overflow-x-auto m-0 p-0 leading-5"><span class="block w-max min-w-full"><template
      v-for="(line, i) in visibleLines"
      :key="i"
    ><span
        :class="[
          'block px-3 min-w-0',
          line.kind === 'header'   ? 'bg-muted text-muted-foreground'
          : line.kind === 'add'    ? 'bg-[#f0fff4] dark:bg-[#1b4721]'
          : line.kind === 'remove' ? 'bg-[#ffeef0] dark:bg-[#78191b]'
          : '',
          markedLine !== undefined && line.contentIndex === markedLine
            ? 'border-l-2 border-yellow-400'
            : 'border-l-2 border-transparent',
        ]"
      ><span
          :class="[
            'select-none',
            line.kind === 'add'    ? 'text-green-600 dark:text-green-400'
            : line.kind === 'remove' ? 'text-red-500 dark:text-red-400'
            : 'text-muted-foreground',
          ]"
        >{{ line.prefix }}</span><!-- --><span v-html="line.highlighted" /></span></template></span></pre>
  </div>
</template>
