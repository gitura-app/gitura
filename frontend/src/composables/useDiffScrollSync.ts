import { computed, nextTick, reactive, ref, shallowRef, watch, onBeforeUnmount, type Ref } from 'vue'
import { useElementSize, useResizeObserver } from '@vueuse/core'
import { syncScrollTop, type BlockKind, type Edge, type Side, type SplitLayout } from '@/lib/diff/diffLayout'

/** How a file's diff is laid out: two panes side by side, one side only, or both sides in one pane. */
export type DiffMode = 'split' | 'left' | 'right' | 'unified'

interface PaneMetrics {
  top: number[]
  bottom: number[]
  height: number
}

const SHAPE: Record<BlockKind, string> = {
  added: 'fill-diff-add-bg/20 stroke-diff-add-bg/70',
  deleted: 'fill-diff-del-bg/20 stroke-diff-del-bg/70',
  modified: 'fill-info-bg/20 stroke-info-bg/70',
}

/**
 * Scrolls a split diff's panes together: each scrolls on its own, and the one the user drives maps its position
 * through the sync points, so through a change block the side with fewer lines moves slower. Also draws the
 * connectors between the panes' change blocks.
 */
export function useDiffScrollSync(layout: Readonly<Ref<SplitLayout>>, mode: Readonly<Ref<DiffMode>>, inlineKeys: Readonly<Ref<Set<string>>>, fileKey: () => string) {
  const scrollEls = { LEFT: ref<HTMLElement | null>(null), RIGHT: ref<HTMLElement | null>(null) }
  const gutterEl = ref<HTMLElement | null>(null)
  const setScrollEl = (side: Side, el: unknown) => (scrollEls[side].value = el as HTMLElement | null)
  const setGutterEl = (el: unknown) => (gutterEl.value = el as HTMLElement | null)
  const { width: gutterW, height: gutterH } = useElementSize(gutterEl)
  const master = ref<Side>('RIGHT')
  const scrollTop = reactive<Record<Side, number>>({ LEFT: 0, RIGHT: 0 })
  const scrollLeft: Record<Side, number> = { LEFT: 0, RIGHT: 0 }

  const metrics = ref<Record<Side, PaneMetrics> | null>(null)

  const contentEl = (side: Side) => (scrollEls[side].value?.firstElementChild as HTMLElement | null) ?? null

  function measurePane(side: Side): PaneMetrics | null {
    const content = contentEl(side)
    if (!content) return null
    const items = side === 'LEFT' ? layout.value.left : layout.value.right
    const top: number[] = []
    const bottom: number[] = []
    Array.from(content.children).forEach((child, i) => {
      const el = child as HTMLElement
      const type = items[i]?.type
      top.push(el.offsetTop)
      bottom.push(
        type === 'line' ? el.offsetTop + (el.firstElementChild as HTMLElement).offsetHeight
          : type === 'mark' ? el.offsetTop
            : el.offsetTop + el.offsetHeight,
      )
    })
    return { top, bottom, height: content.offsetHeight }
  }

  function measure(): void {
    const l = mode.value === 'split' ? measurePane('LEFT') : null
    const r = mode.value === 'split' ? measurePane('RIGHT') : null
    metrics.value = l && r ? { LEFT: l, RIGHT: r } : null
    shifts.value = NO_SHIFT
  }

  // ── Gliding rows ───────────────────────────────────────────────────────────
  // A full measure on every frame of a glide drops frames; one height read per gliding row moves everything below it instead.

  /** Rows in mid-glide: the pane item each sits in, and its height at the last measure. */
  const glides = new Map<HTMLElement, { side: Side; item: number; from: number }>()
  const NO_SHIFT: Record<Side, [afterItem: number, dy: number][]> = { LEFT: [], RIGHT: [] }
  /** How far each gliding row has pushed the items after it since the last measure. */
  const shifts = shallowRef(NO_SHIFT)
  let glideFrame = 0
  // A glide's start event arrives a frame late, so its starting height is read together with a fresh measure.
  let rebase = false

  function followGlides(): void {
    // A row removed mid-glide sends no end event.
    for (const el of glides.keys()) if (!el.isConnected || !el.getAnimations().length) glides.delete(el)
    glideFrame = glides.size ? requestAnimationFrame(followGlides) : 0
    if (rebase || !glides.size) {
      measure()
      for (const [el, glide] of glides) glide.from = el.offsetHeight
      rebase = false
      return
    }
    const next: typeof NO_SHIFT = { LEFT: [], RIGHT: [] }
    for (const [el, glide] of glides) next[glide.side].push([glide.item, el.offsetHeight - glide.from])
    shifts.value = next
  }

  function onGlide(side: Side, event: TransitionEvent): void {
    const content = contentEl(side)
    const el = event.target as HTMLElement
    if (event.propertyName !== 'grid-template-rows' || !content?.contains(el)) return
    if (event.type !== 'transitionrun') {
      glides.delete(el)
      return
    }
    let item = el
    while (item.parentElement && item.parentElement !== content) item = item.parentElement
    glides.set(el, { side, item: Array.prototype.indexOf.call(content.children, item), from: 0 })
    rebase = true
    glideFrame ||= requestAnimationFrame(followGlides)
  }
  onBeforeUnmount(() => cancelAnimationFrame(glideFrame))

  useResizeObserver(() => [contentEl('LEFT'), contentEl('RIGHT')], () => glides.size || measure())
  watch([layout, inlineKeys, mode], () => nextTick(() => glides.size || measure()))

  const shiftAt = (side: Side, item: number) =>
    shifts.value[side].reduce((sum, [after, dy]) => (after < item ? sum + dy : sum), 0)
  const pos = (side: Side, m: PaneMetrics, e: Edge) =>
    ((e.at === 'top' ? m.top : m.bottom)[e.item] ?? 0) + shiftAt(side, e.item)

  const syncPoints = computed<[number, number][]>(() => {
    const m = metrics.value
    if (!m) return []
    return [
      [0, 0],
      ...layout.value.sync.map((p): [number, number] => [pos('LEFT', m.LEFT, p.left), pos('RIGHT', m.RIGHT, p.right)]),
      [m.LEFT.height + shiftAt('LEFT', Infinity), m.RIGHT.height + shiftAt('RIGHT', Infinity)],
    ]
  })

  function onScroll(side: Side): void {
    const el = scrollEls[side].value
    if (!el) return
    // Moved by anything but following the other pane (keys sent from outside it, a scrollbar drag): it leads from here.
    if (side !== master.value && Math.abs(el.scrollTop - scrollTop[side]) > 1) master.value = side
    scrollTop[side] = el.scrollTop
    // Only follow sideways moves: a shorter pane clamps scrollLeft, and copying it on every
    // vertical scroll would yank the other pane back.
    const movedSideways = el.scrollLeft !== scrollLeft[side]
    scrollLeft[side] = el.scrollLeft
    if (side !== master.value) return
    const other: Side = side === 'LEFT' ? 'RIGHT' : 'LEFT'
    const target = scrollEls[other].value
    if (target && movedSideways) {
      target.scrollLeft = el.scrollLeft
      scrollLeft[other] = target.scrollLeft
    }
    if (!target || !syncPoints.value.length) return
    const points = side === 'LEFT' ? syncPoints.value : syncPoints.value.map(([l, r]): [number, number] => [r, l])
    target.scrollTop = syncScrollTop(
      points,
      el.scrollTop,
      el.scrollHeight - el.clientHeight,
      target.scrollHeight - target.clientHeight,
      el.clientHeight,
    )
    scrollTop[other] = target.scrollTop
  }

  /** The pane under the wheel leads; when it can't move that way (it fits, or is at its end), the other pane takes the wheel. */
  function onWheel(side: Side, event: WheelEvent): void {
    master.value = side
    const el = scrollEls[side].value
    const other: Side = side === 'LEFT' ? 'RIGHT' : 'LEFT'
    const target = scrollEls[other].value
    if (!el || !target || !event.deltaY) return
    const stuck = event.deltaY > 0 ? el.scrollTop >= el.scrollHeight - el.clientHeight - 1 : el.scrollTop <= 0
    if (!stuck) return
    master.value = other
    target.scrollTop += event.deltaY
  }

  watch(syncPoints, () => onScroll(master.value))
  watch(fileKey, () => {
    master.value = 'RIGHT'
    for (const side of ['LEFT', 'RIGHT'] as const) {
      const el = scrollEls[side].value
      if (el) el.scrollTop = 0
      scrollTop[side] = 0
    }
  })

  const connectors = computed(() => {
    const m = metrics.value
    if (!m) return []
    const w = gutterW.value
    const h = gutterH.value
    const mid = w / 2
    const out: { d: string; cls: string }[] = []
    for (const b of layout.value.blocks) {
      const [l0, l1] = b.left.map((e) => pos('LEFT', m.LEFT, e) - scrollTop.LEFT)
      const [r0, r1] = b.right.map((e) => pos('RIGHT', m.RIGHT, e) - scrollTop.RIGHT)
      if (Math.max(l1, r1) < 0 || Math.min(l0, r0) > h) continue
      out.push({
        d: `M0,${l0} C${mid},${l0} ${mid},${r0} ${w},${r0} L${w},${r1} C${mid},${r1} ${mid},${l1} 0,${l1} Z`,
        cls: SHAPE[b.kind],
      })
    }
    return out
  })

  return { scrollEls, contentEl, master, setScrollEl, setGutterEl, gutterW, gutterH, onScroll, onGlide, onWheel, connectors }
}
