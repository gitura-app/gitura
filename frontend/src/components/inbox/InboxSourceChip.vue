<script setup lang="ts">
import { X } from '@lucide/vue'
import { cn } from '@/lib/utils'

/** An item's source as a chip; clicking it shows only that source, or, when clearable, every source again. */
defineProps<{ source: string; hue: string; active?: boolean; clearable?: boolean; class?: string }>()
defineEmits<{ (e: 'pick'): void }>()
</script>

<template>
  <button
    type="button"
    :class="cn(
      'inline-flex max-w-full items-center gap-1.5 rounded-full border px-2 py-px text-[0.6875rem] leading-4 transition-colors duration-fast hover:border-foreground/40 hover:text-foreground',
      active ? 'border-foreground/40 bg-accent text-foreground' : 'border-border text-muted-foreground',
      $props.class,
    )"
    :title="clearable ? 'Show every source' : `Show only ${source}`"
    :aria-pressed="clearable ? undefined : active"
    @click.stop="$emit('pick')"
  >
    <span class="size-1.5 shrink-0 rounded-full" :class="hue" aria-hidden="true" />
    <span class="truncate">{{ source }}</span>
    <X v-if="clearable" class="size-3 shrink-0" aria-hidden="true" />
  </button>
</template>
