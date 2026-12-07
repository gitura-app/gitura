<script setup lang="ts">
import { User, X } from '@lucide/vue'

defineProps<{ text: string }>()
const emit = defineEmits<{ (e: 'remove'): void }>()
</script>

<template>
  <div class="rounded-md border border-dashed border-border p-2 text-sm">
    <p class="mb-1 flex items-center gap-1 text-xs text-muted-foreground">
      <User class="size-3.5" aria-hidden="true" /> You · not sent yet
      <button type="button" aria-label="Remove this note" class="ml-auto rounded hover:bg-muted" @click="emit('remove')"><X class="size-3" /></button>
    </p>
    <p class="whitespace-pre-wrap">{{ text }}</p>
  </div>
</template>
