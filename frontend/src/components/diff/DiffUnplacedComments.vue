<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
import DiffInlineThread from './DiffInlineThread.vue'
import DiffDraftComment from './DiffDraftComment.vue'
import GlideList from '@/components/motion/GlideList.vue'
import Reveal from '@/components/motion/Reveal.vue'
import type * as model from '@/types/model'

defineProps<{
  threads: model.CommentThreadDTO[]
  drafts: { draft: model.DraftCommentDTO; key: string }[]
  /** Pending replies inside these threads. */
  pendingReplies?: number
  draftsStale?: boolean
  /** Some drafts were written on another range of the submodule holding the file. */
  otherRange: boolean
  language: string
  /** Rows the strip opens with don't animate, later ones do. */
  appear: boolean
  freshGlow: (key: string) => Record<string, boolean>
}>()

const open = defineModel<boolean>('open', { required: true })

const emit = defineEmits<{
  (e: 'resolve', rootId: number): void
  (e: 'unresolve', rootId: number): void
  (e: 'reply-sent', comment: model.ReviewCommentDTO): void
  (e: 'ran'): void
}>()
</script>

<template>
  <!-- The bottom line is a shadow, not a border, so the box can close to nothing. -->
  <div class="grid max-h-[40%] shrink-0 grid-rows-[auto_minmax(0,1fr)] bg-muted/20 shadow-[inset_0_-1px_0_var(--color-border)]">
    <button
      type="button"
      class="flex w-full items-center gap-2 px-4 py-2 text-left text-xs text-muted-foreground transition-colors duration-fast hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring focus-visible:-outline-offset-2"
      :aria-expanded="open"
      @click="open = !open"
    >
      <ChevronRight class="size-3.5 shrink-0 transition-transform duration-fast" :class="{ 'rotate-90': open }" />
      <span>{{ threads.length + drafts.length }} comment{{ threads.length + drafts.length === 1 ? '' : 's' }} outside the visible diff<span v-if="drafts.length + (pendingReplies ?? 0)"> · {{ drafts.length + (pendingReplies ?? 0) }} pending</span></span>
    </button>
    <Reveal axis="y" :open="open" class="min-h-0 [&>div]:grid">
    <div class="min-h-0 overflow-y-auto">
      <div class="py-1">
        <GlideList v-slot="{ item: t }" :items="threads" :item-key="(t) => t.root_id" :appear="appear">
          <div class="grid">
            <div class="min-h-0 min-w-0">
              <DiffInlineThread
                :thread="t"
                :language="language"
                :class="freshGlow(`thread:${t.root_id}`)"
                @resolve="emit('resolve', $event)"
                @unresolve="emit('unresolve', $event)"
                @reply-sent="emit('reply-sent', $event)"
                @ran="emit('ran')"
              />
            </div>
          </div>
        </GlideList>
        <p v-if="drafts.length" class="px-4 pt-1 text-xs text-muted-foreground">
          {{ draftsStale
            ? 'Your pending comments were written against an earlier commit and will be submitted against it'
            : otherRange
              ? 'Pending comments written on an earlier change of this submodule'
              : 'Pending comments outside the visible diff' }}
        </p>
        <GlideList v-slot="{ item: d }" :items="drafts" :item-key="(d) => d.key" :appear="appear">
          <div class="grid"><div class="min-h-0 min-w-0"><DiffDraftComment :draft="d.draft" :class="freshGlow(d.key)" /></div></div>
        </GlideList>
      </div>
    </div>
    </Reveal>
  </div>
</template>
