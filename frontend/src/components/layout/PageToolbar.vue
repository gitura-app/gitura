<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** The one bar a page or pane gets under the title strip: 40px high (48px on a phone), controls at Button size xs and text-xs. */
const props = defineProps<{ class?: HTMLAttributes['class'] }>()
</script>

<template>
  <div :class="cn('flex min-h-10 max-md:min-h-12 shrink-0 items-center gap-2 border-b border-border px-3 text-xs', props.class)">
    <slot />
  </div>
</template>
