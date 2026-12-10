<script setup lang="ts">
/** Drag or arrow-key handle on a side pane's right edge; the model setter clamps. */
const width = defineModel<number>({ required: true })
defineProps<{ label: string; min: number; max: number }>()

let from: { x: number; width: number } | null = null
function start(event: PointerEvent): void {
  from = { x: event.clientX, width: width.value }
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}
function move(event: PointerEvent): void {
  if (from) width.value = from.width + event.clientX - from.x
}
const stop = () => (from = null)
</script>

<template>
  <div
    role="separator"
    aria-orientation="vertical"
    :aria-label="label"
    :aria-valuenow="width"
    :aria-valuemin="min"
    :aria-valuemax="max"
    tabindex="0"
    class="-ml-1 w-1 shrink-0 max-md:hidden cursor-col-resize touch-none outline-none transition-[background-color] duration-fast hover:bg-primary/40 focus-visible:bg-primary/40"
    @pointerdown.prevent="start"
    @pointermove="move"
    @pointerup="stop"
    @pointercancel="stop"
    @keydown.left.prevent="width -= 16"
    @keydown.right.prevent="width += 16"
  />
</template>
