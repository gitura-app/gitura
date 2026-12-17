import { computed, nextTick, ref, watch } from 'vue'
import type { ComponentPublicInstance, Ref } from 'vue'
import { reducedMotion } from '@/components/motion/wow'

/** glide: rows fade and the rest move (the user's own change). settle: new rows fade in, nothing moves (background refresh). cut: no motion (typing). */
export type RowMotion = 'glide' | 'settle' | 'cut'

// Moving rows one by one drops a frame somewhere between 100 and 200 rows; a longer list changes in one frame and fades in as a block.
const maxGlidingRows = 100
const blockFade = ['animate-in', 'fade-in-0', 'animation-duration-base']

/**
 * How the PR list's rows move when `items` changes: the TransitionGroup's classes, its height following its rows, and the
 * hovered row leaning toward the pointer. Bind `rowsEl` as the TransitionGroup's ref.
 */
export function useRowMotion(items: Readonly<Ref<readonly unknown[]>>) {
  const rowMotion = ref<RowMotion>('glide')
  let renderedRows = 0
  function tooManyRows(): boolean {
    return Math.max(renderedRows, items.value.length) > maxGlidingRows
  }

  const rowMotionProps = computed(() => {
    if (rowMotion.value === 'cut' || tooManyRows()) return { css: false }
    if (rowMotion.value === 'settle') {
      return { enterActiveClass: 'transition-opacity', enterFromClass: 'opacity-0', leaveActiveClass: 'hidden' }
    }
    return {
      // Spelled differently from the enter and leave classes: Vue strips the move classes when the move ends.
      moveClass: 'transition-[transform,opacity] duration-slower ease-spring',
      enterActiveClass: 'transition-[opacity,scale,translate] duration-(--transition-duration-slower) ease-(--ease-spring)',
      enterFromClass: 'opacity-0 scale-90 translate-y-4',
      // A leaving row is moved too (it drops out of flow); important, so its quick exit beats the move's spring.
      leaveActiveClass: 'absolute! inset-x-0 transition-[opacity,scale,transform]! duration-fast! ease-out!',
      leaveToClass: 'opacity-0 scale-95',
    }
  })

  /** Applies `mode` to the list change made in this tick only. */
  function rowMotionOnce(mode: RowMotion): void {
    rowMotion.value = mode
    void nextTick(() => { rowMotion.value = 'glide' })
  }

  const rowsEl = ref<ComponentPublicInstance | null>(null)

  function freezeOpacity(el: Element): void {
    (el as HTMLElement).style.opacity = getComputedStyle(el).opacity
  }

  function rowsHeightDone(e: TransitionEvent): void {
    if (e.propertyName === 'height') (e.currentTarget as HTMLElement).style.height = ''
  }

  function rowsFadeDone(e: AnimationEvent): void {
    (e.currentTarget as HTMLElement).classList.remove(...blockFade)
  }

  // The card's bottom edge follows its rows: animate the list from its old height to the new one.
  watch(items, (list) => {
    const ul = rowsEl.value?.$el as HTMLElement | undefined
    const block = tooManyRows()
    void nextTick(() => { renderedRows = list.length })
    if (!ul || rowMotion.value !== 'glide') return
    if (block) {
      ul.classList.remove(...blockFade)
      void nextTick(() => ul.classList.add(...blockFade))
      return
    }
    const from = ul.offsetHeight
    void nextTick(() => {
      if (!ul.isConnected) return
      ul.style.height = ''
      const to = ul.offsetHeight
      if (to === from) return
      ul.style.height = `${from}px`
      void ul.offsetHeight
      ul.style.height = `${to}px`
    })
  }, { flush: 'pre' })

  // Not v-pointer on the list: a custom property set there is inherited, so every pointer move would restyle every row
  // (70ms a move at 160 rows). Only the hovered row learns where the pointer is.
  // The list is measured once a hover, and the row written once a frame: measuring each move forced a layout after the last write.
  let listBox: DOMRect | undefined
  let pointerFrame = 0
  function trackPointer(e: PointerEvent): void {
    if (!(e.currentTarget instanceof HTMLElement) || !(e.target instanceof Element)) return
    if (!listBox) {
      if (reducedMotion()) return
      listBox = e.currentTarget.getBoundingClientRect()
    }
    const box = listBox
    const row = e.target.closest<HTMLElement>('li')
    const x = e.clientX
    cancelAnimationFrame(pointerFrame)
    pointerFrame = requestAnimationFrame(() => row?.style.setProperty('--px', String((x - box.x) / box.width - 0.5)))
  }
  function forgetPointer(): void {
    cancelAnimationFrame(pointerFrame)
    listBox = undefined
  }

  return { rowMotion, rowMotionProps, rowMotionOnce, rowsEl, freezeOpacity, rowsHeightDone, rowsFadeDone, trackPointer, forgetPointer }
}
