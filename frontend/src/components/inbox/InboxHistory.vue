<script setup lang="ts">
import { Bot, CircleAlert, CircleCheck, CircleDot, MessageSquareReply, RefreshCw, X } from '@lucide/vue'
import type { Component } from 'vue'
import type * as model from '@/types/model'
import { age, eventLabel } from '@/lib/inbox'

/** An item's log, oldest first. */
defineProps<{ events: model.InboxEvent[] }>()

const ICON: Record<string, Component> = { posted: CircleDot, reposted: RefreshCw, response: MessageSquareReply, command: CircleCheck, closed: Bot, dismissed: X }
const exact = (at: string) => new Date(at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
</script>

<template>
  <ol class="space-y-2 text-xs">
    <li v-for="e in events" :key="e.seq" class="flex gap-2 animate-in fade-in-0 animation-duration-base">
      <component
        :is="e.error ? CircleAlert : ICON[e.kind] ?? CircleDot"
        class="mt-px size-3.5 shrink-0"
        :class="e.error ? 'text-destructive' : 'text-muted-foreground'"
        aria-hidden="true"
      />
      <div class="min-w-0 flex-1">
        <div class="flex justify-between gap-2">
          <span>{{ eventLabel(e) }}</span>
          <time class="shrink-0 text-muted-foreground tabular-nums" :datetime="e.created_at" :title="exact(e.created_at)">{{ age(e.created_at) }}</time>
        </div>
        <p v-if="e.text" class="mt-0.5 whitespace-pre-wrap break-words text-muted-foreground">{{ e.text }}</p>
        <pre v-if="e.output" class="mt-0.5 max-h-40 overflow-auto rounded bg-muted px-1.5 py-1 font-mono whitespace-pre-wrap break-words text-muted-foreground">{{ e.output }}</pre>
        <pre v-if="e.error" class="mt-0.5 max-h-40 overflow-auto rounded bg-destructive/10 px-1.5 py-1 font-mono whitespace-pre-wrap break-words text-destructive">{{ e.error }}</pre>
      </div>
    </li>
  </ol>
</template>
