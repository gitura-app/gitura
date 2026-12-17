import type { PaneItem, Side, SplitLayout } from '@/lib/diff/diffLayout'

/**
 * A row of a unified pane, which lists both sides: each line carries its side, and an unchanged line carries its base
 * line number in `alt`, where a comment made on the base side of the split view sits.
 */
export type UnifiedItem = PaneItem & { side?: Side; alt?: number }

export interface UnifiedLayout {
  items: UnifiedItem[]
  /** Index of each change block's first row. */
  blockStarts: number[]
}

/** Interleaves a split layout's panes: unchanged lines and gaps once, each change block's removed lines above its added ones. */
export function unifyLayout({ left, right }: SplitLayout): UnifiedLayout {
  const items: UnifiedItem[] = []
  const blockStarts: number[] = []
  const blockOf = (item: PaneItem | undefined) => (!item || item.type === 'gap' ? -1 : item.block)
  const take = (pane: PaneItem[], at: number, side: Side, block: number): number => {
    for (; at < pane.length && blockOf(pane[at]) === block; at++) {
      const item = pane[at]
      if (item.type === 'line') items.push({ ...item, side })
    }
    return at
  }
  let i = 0
  let j = 0
  // Both panes list the same gaps and unchanged lines in the same order, and every block on both (a mark where it has no lines).
  while (i < left.length && j < right.length) {
    const l = left[i]
    const r = right[j]
    const block = blockOf(l)
    if (block < 0) {
      items.push(l.type === 'line' && r.type === 'line' ? { ...r, side: 'RIGHT', alt: l.no } : r)
      i++
      j++
      continue
    }
    blockStarts.push(items.length)
    i = take(left, i, 'LEFT', block)
    j = take(right, j, 'RIGHT', block)
  }
  return { items, blockStarts }
}
