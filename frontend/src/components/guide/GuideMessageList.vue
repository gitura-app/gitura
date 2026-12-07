<script setup lang="ts">
import { Bot, User } from '@lucide/vue'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'

// Guided review and design grill messages both fit this shape.
defineProps<{ messages: { seq: number; author: string; body: string; imported?: boolean }[] }>()
</script>

<template>
  <ol class="space-y-2">
    <li v-for="m in messages" :key="m.seq" class="rounded-md border border-border p-2" :class="m.author === 'agent' && 'bg-muted/40'">
      <div class="mb-1 flex items-center gap-1 text-xs text-muted-foreground">
        <component :is="m.author === 'agent' ? Bot : User" class="size-3.5" aria-hidden="true" />
        {{ m.author === 'agent' ? 'Agent' : m.imported ? 'Reviewer' : 'You' }}
        <span v-if="m.imported">· from the shared tour</span>
      </div>
      <PlainMarkdownBody :content="m.body" />
    </li>
  </ol>
</template>
