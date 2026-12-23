import { computed, onActivated, onDeactivated, onUnmounted, shallowRef, watchEffect } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import type { ReviewTab } from './useReviewTabs'

// Below Tailwind's md breakpoint: keep in step with the max-md: classes that hide the pane a phone doesn't show.
const mobile = useMediaQuery('(max-width: 767px)')

/** Whether the window is phone-sized: the app shows a bottom tab bar instead of the rail, and one pane at a time. */
export function useMobile() {
  return mobile
}

/** Where the title strip's back arrow goes while a page shows its detail pane in place of its list on a phone. */
export interface PaneBack {
  label: string
  go: () => void
  /** The review view whose list `go` returns to; tapping that view's button in the bottom bar goes there too. */
  tab?: ReviewTab
}

// Nested views (a guide stop around a file's diff) each push one; closing the inner view hands the arrow back to the outer.
const backs = shallowRef<PaneBack[]>([])

/** The back target of the innermost view shown now, or null. The title strip reads it. */
export const paneBack = computed(() => backs.value.at(-1) ?? null)

/**
 * Points the title strip's back arrow at `go` while `open()` is true on a phone, e.g. while a list's detail pane fills the
 * screen, so one arrow leaves the innermost view first.
 */
export function usePaneBack(open: () => boolean, label: string, go: () => void, tab?: ReviewTab) {
  const back: PaneBack = { label, go, tab }
  const clear = () => {
    if (backs.value.includes(back)) backs.value = backs.value.filter((b) => b !== back)
  }
  const sync = () => {
    if (!(mobile.value && open())) clear()
    else if (!backs.value.includes(back)) backs.value = [...backs.value, back]
  }
  watchEffect(sync)
  onActivated(sync)
  onDeactivated(clear)
  onUnmounted(clear)
}
