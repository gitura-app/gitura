/** Background of a list-pane row: accent when selected, a lighter accent on hover otherwise. */
export function rowTone(selected = false): string {
  return selected ? 'bg-accent text-accent-foreground' : 'hover:bg-accent/60'
}

/** Padding of a list-pane row. */
export const ROW_PAD = 'px-3 py-2.5'

/** Height of a file-tree row: line height, not padding, so a closing row can shrink to nothing. */
export const ROW_PAD_COMPACT = 'leading-7'
