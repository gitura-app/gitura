<script setup lang="ts">
import { ref, useTemplateRef, type HTMLAttributes } from 'vue'
import { useIntersectionObserver } from '@vueuse/core'
import { cn } from '@/lib/utils'

/** Where the user writes to an agent: the last child of a scrolling pane, floating over the content until the pane is scrolled to its end. */
const props = defineProps<{ class?: HTMLAttributes['class'] }>()

const el = useTemplateRef('el')
const floating = ref(false)
// Sticky at -1px, so while it floats one pixel sits past the scrollport and it is never wholly in view. The 2px
// margin below keeps it wholly in view at the end of the pane, even where layout rounds it a fraction past the edge.
useIntersectionObserver(el, ([e]) => (floating.value = !!e && e.intersectionRatio < 1), { threshold: 1 })
</script>

<template>
  <footer
    ref="el"
    :class="cn(
      'sticky -bottom-px z-10 mb-0.5 space-y-2 border-t bg-background py-3 transition-[border-color,box-shadow] duration-fast',
      floating ? 'border-border shadow-[0_-6px_16px_-8px_rgb(0_0_0/0.14)]' : 'border-transparent',
      props.class,
    )"
  >
    <slot />
    <div v-if="$slots.start || $slots.end" class="flex flex-wrap items-center gap-2">
      <slot name="start" />
      <span class="flex-1" />
      <slot name="end" />
    </div>
  </footer>
</template>
