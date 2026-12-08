<script setup lang="ts">
import type { Component, HTMLAttributes } from 'vue'
import { Loader2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { TEXT_SWAP } from '@/components/motion/motion'
import { cn } from '@/lib/utils'

/**
 * Fills a page or pane with one centred message: an error with Retry when `error` is set (under `title` if given;
 * `wait` holds Retry off and counts it down, e.g. "1:30"), a spinner over the `loading` label (a present participle
 * ending in "…") while it loads, else `icon` and `title` over the slot.
 */
const props = defineProps<{
  error?: string
  busy?: boolean
  loading?: string
  icon?: Component
  title?: string
  wait?: string
  class?: HTMLAttributes['class']
}>()
const emit = defineEmits<{ (e: 'retry'): void }>()
</script>

<template>
  <!-- A load shows only once the wait is real, so a fast one goes straight to the content. -->
  <div
    :role="error ? 'alert' : loading ? 'status' : undefined"
    :class="cn(
      'flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center text-sm text-muted-foreground animate-in fade-in-0 animation-duration-base',
      loading && !error && 'delay-200 fill-mode-backwards',
      props.class,
    )"
  >
    <Loader2 v-if="loading && !error" class="size-6 animate-spin" aria-hidden="true" />
    <component :is="icon" v-else-if="icon" class="size-8 opacity-40" aria-hidden="true" />
    <template v-if="error">
      <p v-if="title" class="font-medium text-foreground">{{ title }}</p>
      <!-- Dims while the retry runs; a different message cross-fades in the same cell. -->
      <div class="grid w-full transition-opacity" :class="busy && 'opacity-50 delay-200'">
        <Transition v-bind="TEXT_SWAP">
          <p :key="error" class="wow-shake [grid-area:1/1]" :class="wait ? 'text-warning' : 'text-destructive'">{{ error }}</p>
        </Transition>
      </div>
      <Button variant="outline" size="sm" :disabled="busy || !!wait" @click="emit('retry')"><BusyLabel :busy="!!busy">{{ wait ? `Retry in ${wait}` : 'Retry' }}</BusyLabel></Button>
    </template>
    <template v-else>
      <p v-if="loading">{{ loading }}</p>
      <p v-else-if="title" class="font-medium text-foreground">{{ title }}</p>
      <slot />
    </template>
  </div>
</template>
