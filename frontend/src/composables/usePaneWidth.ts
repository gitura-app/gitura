import { computed, type WritableComputedRef } from 'vue'
import { useLocalStorage, useWindowSize } from '@vueuse/core'

/** A side pane's saved width, kept between min and a share of the window so a width saved on a wide screen can't squeeze the rest. */
export function usePaneWidth(key: string, initial: number, min: number, maxShare: number, maxPx: number) {
  const saved = useLocalStorage(key, initial)
  const { width: windowWidth } = useWindowSize()
  const max = computed(() => Math.max(min, Math.min(maxPx, Math.round(windowWidth.value * maxShare))))
  const clamp = (w: number) => Math.round(Math.min(max.value, Math.max(min, w)))
  const width: WritableComputedRef<number> = computed({ get: () => clamp(saved.value), set: (w) => (saved.value = clamp(w)) })
  return { width, min, max }
}
