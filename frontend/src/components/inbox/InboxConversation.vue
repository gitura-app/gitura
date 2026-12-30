<script setup lang="ts">
import { Bot, CircleAlert, CircleCheck, CircleDot, RefreshCw, User, X } from '@lucide/vue'
import type { Component } from 'vue'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import type * as model from '@/types/model'
import { eventLabel } from '@/lib/agents/inbox'
import { formatAge, formatDateTime } from '@/lib/time'

/** What followed an item's post, oldest first: the user's and the agent's messages as cards, everything else as a line between them. */
defineProps<{ events: model.InboxEvent[] }>()

const ICON: Record<string, Component> = { reposted: RefreshCw, message: Bot, response: User, command: CircleCheck, closed: Bot, dismissed: X }
const CARD: Record<string, string> = { message: 'rounded-md border border-border bg-muted/40 p-3', response: 'rounded-md border border-border p-3' }
</script>

<template>
  <ol class="space-y-3 text-xs">
    <li v-for="e in events" :key="e.seq" :data-kind="e.kind" class="animate-in fade-in-0 animation-duration-base" :class="CARD[e.kind] ?? 'px-3'">
      <div class="flex items-center gap-2 text-muted-foreground">
        <component
          :is="e.error ? CircleAlert : ICON[e.kind] ?? CircleDot"
          class="size-3.5 shrink-0"
          :class="e.error && 'text-danger'"
          aria-hidden="true"
        />
        <span class="min-w-0 flex-1 break-words">{{ eventLabel(e) }}</span>
        <time class="shrink-0 tabular-nums" :datetime="e.created_at" :title="formatDateTime(e.created_at)">{{ formatAge(e.created_at) }}</time>
      </div>
      <PlainMarkdownBody v-if="e.kind === 'message'" class="mt-2" :content="e.text ?? ''" />
      <p v-else-if="e.text" class="whitespace-pre-wrap break-words" :class="e.kind === 'response' ? 'mt-2 text-sm' : 'mt-0.5 pl-5.5 text-muted-foreground'">{{ e.text }}</p>
      <pre v-if="e.output" class="mt-1 ml-5.5 max-h-40 overflow-auto rounded bg-muted px-1.5 py-1 font-mono whitespace-pre-wrap break-words text-muted-foreground">{{ e.output }}</pre>
      <pre v-if="e.error" class="mt-1 ml-5.5 max-h-40 overflow-auto rounded bg-destructive/10 px-1.5 py-1 font-mono whitespace-pre-wrap break-words text-danger">{{ e.error }}</pre>
    </li>
  </ol>
</template>
