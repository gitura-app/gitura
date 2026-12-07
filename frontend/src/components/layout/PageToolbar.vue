<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** The one bar a page or pane gets under the title strip: 40px high, controls at h-7 and text-xs. */
const props = defineProps<{ class?: HTMLAttributes['class'] }>()
</script>

<template>
  <div :class="cn('flex min-h-10 shrink-0 items-center gap-2 border-b border-border px-3 text-xs', props.class)">
    <slot />
  </div>
</template>
