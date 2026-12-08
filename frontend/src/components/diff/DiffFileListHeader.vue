<script setup lang="ts">
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import type * as model from '@/bindings/gitura/internal/model'
import CountUp from '@/components/motion/CountUp.vue'
import { TEXT_SWAP } from '@/components/motion/motion'

/** The file list's viewed count and progress bar. Its progress bar spans the nearest positioned ancestor's bottom edge. */
const props = defineProps<{
  files: model.PRFileDTO[]
  /** Why GitHub's viewed state couldn't be loaded, if it couldn't. */
  viewedError?: string
  loading?: boolean
}>()

const emit = defineEmits<{ (e: 'retry-viewed'): void }>()

const changeSummary = computed(() => {
  const added = props.files.filter((f) => f.status === 'added').length
  const removed = props.files.filter((f) => f.status === 'removed').length
  const changed = props.files.length - added - removed
  return [changed && `${changed} modified`, added && `${added} added`, removed && `${removed} deleted`].filter(Boolean).join(' · ')
})
const viewedCount = computed(() => props.files.filter((f) => f.viewed).length)
</script>

<template>
  <Transition enter-active-class="animate-in fade-in-0">
    <div v-if="!loading && files.length > 0" class="flex min-w-0 flex-1 items-center gap-2">
      <!-- Both states share one cell, so they cross-fade in place. -->
      <div class="grid min-w-0 flex-1 items-center">
        <Transition v-bind="TEXT_SWAP">
          <span v-if="viewedError" class="flex min-w-0 items-center gap-2 [grid-area:1/1]">
            <span class="min-w-0 flex-1 truncate text-muted-foreground" :title="viewedError">Viewed status unavailable</span>
            <Button variant="outline" size="xs" class="shrink-0" @click="emit('retry-viewed')">Retry</Button>
          </span>
          <span v-else class="truncate tabular-nums text-muted-foreground [grid-area:1/1]" :title="changeSummary">
            <CountUp :value="viewedCount" /> of {{ files.length }} viewed
          </span>
        </Transition>
      </div>
      <div
        class="absolute inset-x-0 -bottom-px h-0.5 bg-primary/70 origin-left transition-[transform,opacity] duration-show ease-spring"
        :class="{ 'opacity-0': viewedError }"
        :style="{ transform: `scaleX(${viewedCount / files.length})` }"
        role="progressbar"
        aria-label="Files viewed"
        :aria-hidden="!!viewedError"
        :aria-valuenow="viewedCount"
        aria-valuemin="0"
        :aria-valuemax="files.length"
      >
        <!-- Re-keyed so every change of the count lights the bar up once. -->
        <span
          :key="viewedCount"
          aria-hidden="true"
          class="absolute inset-x-0 -top-0.5 bottom-0 [[data-effects=off]_&]:hidden bg-linear-to-r from-wow-1 via-wow-2 to-wow-3 shadow-[0_0_12px_2px_var(--color-wow-2)] animate-out fade-out-0 fill-mode-forwards animation-duration-show"
        />
      </div>
    </div>
  </Transition>
</template>
