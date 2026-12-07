<script setup lang="ts">
import { Bot, User } from '@lucide/vue'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import GlideList from '@/components/motion/GlideList.vue'

// Guided review and design grill messages both fit this shape.
defineProps<{ messages: { seq: number; author: string; body: string; imported?: boolean }[] }>()
</script>

<template>
  <!-- The gap is padding inside each row, so a row gliding open brings its gap with it. -->
  <ol class="-mt-2">
    <GlideList v-slot="{ item: m }" :items="messages" :item-key="(m) => m.seq">
      <li class="grid">
        <div class="min-h-0">
          <div class="mt-2 rounded-md border border-border p-2" :class="m.author === 'agent' && 'bg-muted/40'">
            <div class="mb-1 flex items-center gap-1 text-xs text-muted-foreground">
              <component :is="m.author === 'agent' ? Bot : User" class="size-3.5" aria-hidden="true" />
              {{ m.author === 'agent' ? 'Agent' : m.imported ? 'Reviewer' : 'You' }}
              <span v-if="m.imported">· from the shared tour</span>
            </div>
            <PlainMarkdownBody :content="m.body" />
          </div>
        </div>
      </li>
    </GlideList>
  </ol>
</template>
