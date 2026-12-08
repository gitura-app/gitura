<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { Button } from '@/components/ui/button'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { cn } from '@/lib/utils'

/** Fills a page or pane with one centred message: an error with Retry when `error` is set, else the slot. */
const props = defineProps<{ error?: string; busy?: boolean; class?: HTMLAttributes['class'] }>()
const emit = defineEmits<{ (e: 'retry'): void }>()
</script>

<template>
  <div :class="cn('flex flex-1 flex-col items-center justify-center gap-3 p-6 animate-in fade-in-0 animation-duration-base', props.class)">
    <template v-if="error">
      <p class="text-center text-sm text-destructive wow-shake">{{ error }}</p>
      <Button variant="outline" size="sm" :disabled="busy" @click="emit('retry')"><BusyLabel :busy="!!busy">Retry</BusyLabel></Button>
    </template>
    <slot v-else />
  </div>
</template>
