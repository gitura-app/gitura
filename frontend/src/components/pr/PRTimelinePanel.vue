<script setup lang="ts">
import { computed } from 'vue'
import { CornerDownRight, GitCommitHorizontal, MessageSquare, MessageSquareCode } from '@lucide/vue'
import type * as model from '@/types/model'
import ThreadStateBadge from '@/components/comment/ThreadStateBadge.vue'
import GuideVerdictIcon from '@/components/guide/GuideVerdictIcon.vue'
import { EmptyNote, PageState } from '@/components/layout'
import { buildTimeline, reviewState, type TimelineEntry } from '@/lib/pr/timeline'
import { formatDateTime } from '@/lib/time'

const props = defineProps<{
  timeline: model.PRTimelineDTO | null
  threads: model.CommentThreadDTO[]
  /** Why the timeline could not be loaded. */
  error?: string
}>()
const emit = defineEmits<{ (e: 'retry'): void }>()

const entries = computed(() => (props.timeline ? buildTimeline(props.timeline, props.threads) : []))

function icon(e: Exclude<TimelineEntry, { kind: 'review' }>) {
  if (e.kind === 'commit') return GitCommitHorizontal
  if (e.kind === 'comment') return MessageSquare
  return e.reply ? CornerDownRight : MessageSquareCode
}

function author(e: TimelineEntry): string {
  return e.kind === 'commit' ? e.commit.author_login : e.kind === 'review' ? e.review.author_login : e.comment.author_login
}

function action(e: TimelineEntry): string {
  if (e.kind === 'commit') return 'committed'
  if (e.kind === 'comment') return 'commented'
  if (e.kind === 'review') return `${reviewState(e.review.state).verb} · Review ${e.number}`
  return `${e.reply ? 'replied on' : 'commented on'} ${e.thread.path}${e.thread.line ? `:${e.thread.line}` : ''}`
}

function excerpt(e: TimelineEntry): string {
  const body = e.kind === 'commit' ? e.commit.headline : e.kind === 'review' ? e.review.body : e.comment.body
  return body.trim().split('\n')[0].replace(/[*`#>]+/g, '').trim()
}

function key(e: TimelineEntry): string {
  return e.kind === 'commit' ? `c:${e.commit.sha}` : e.kind === 'review' ? `r:${e.review.review_id}` : `${e.kind}:${e.comment.id}`
}
</script>

<template>
  <div>
    <PageState v-if="!timeline" title="Could not load the timeline" :error="error" loading="Loading timeline…" @retry="emit('retry')" />
    <EmptyNote v-else-if="entries.length === 0">Nothing has happened on this pull request yet.</EmptyNote>
    <ol v-else aria-label="Pull request timeline">
      <li
        v-for="e in entries"
        :key="key(e)"
        class="relative flex gap-3 pb-3 before:absolute before:top-7 before:bottom-0 before:left-3.5 before:w-px before:bg-border last:before:hidden"
        :class="e.kind === 'thread' && e.reply && 'pl-6 before:left-9.5'"
      >
        <span
          class="relative grid size-7 shrink-0 place-items-center rounded-full border"
          :class="e.kind === 'commit' ? 'border-primary/40 bg-primary/10 text-primary' : 'border-border bg-muted text-muted-foreground'"
        >
          <GuideVerdictIcon v-if="e.kind === 'review'" :verdict="reviewState(e.review.state).verdict" aria-hidden="true" />
          <component :is="icon(e)" v-else class="size-3.5" />
        </span>
        <div class="min-w-0 flex-1 pt-1">
          <div class="flex items-center gap-2 text-sm max-md:flex-wrap max-md:gap-y-0.5">
            <span class="font-medium max-md:min-w-0 max-md:truncate">{{ author(e) }}</span>
            <span class="min-w-0 truncate text-muted-foreground">{{ action(e) }}</span>
            <template v-if="e.kind === 'thread' && !e.reply">
              <ThreadStateBadge v-if="e.thread.resolved" state="resolved" />
              <ThreadStateBadge v-if="e.thread.outdated" state="outdated" />
            </template>
            <span class="ml-auto shrink-0 text-xs text-muted-foreground tabular-nums">{{ formatDateTime(e.at) }}</span>
          </div>
          <p v-if="excerpt(e)" class="mt-0.5 truncate text-xs text-muted-foreground">
            <a v-if="e.kind === 'commit'" :href="e.commit.html_url" class="mr-1.5 font-mono text-foreground hover:underline">{{ e.commit.sha.slice(0, 7) }}</a>{{ excerpt(e) }}
          </p>
        </div>
      </li>
    </ol>
  </div>
</template>
