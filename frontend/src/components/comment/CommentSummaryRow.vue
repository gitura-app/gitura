<script setup lang="ts">
// One row per component, so selecting a thread re-renders two rows and not the whole list.
import { computed, ref, watch } from 'vue'
import type * as model from '@/types/model'
import { Badge } from '@/components/ui/badge'
import { Loader2, CheckCircle2, XCircle, MinusCircle } from '@lucide/vue'
import { useRuns } from '@/composables/useRuns'
import { useAvatarFallback } from '@/composables/useAvatarFallback'
import { collapseX, collapsibleX, scaleIn } from '@/components/motion/motion'
import DrawnCheck from './DrawnCheck.vue'
import { ROW_PAD, rowTone } from '@/lib/listRow'

const props = defineProps<{
  thread: model.CommentThreadDTO
  index: number
  selected: boolean
  reviewLabel: string
  /** An agent proposes a reply to the thread. */
  proposed?: boolean
  /** Part of the list's opening cascade. */
  cascade?: boolean
}>()

const emit = defineEmits<{
  (e: 'select', index: number): void
  /** Arrow, Home and End keys: the index the selection should move to; Infinity is the last. */
  (e: 'move', index: number): void
}>()

const { runsForThread } = useRuns()
const { avatarSrc, handleAvatarError, avatarInitial } = useAvatarFallback()

const root = computed(() => props.thread.comments?.[0] ?? null)
const avatarKey = computed(() => `thread:${props.thread.root_id}`)
const avatar = computed(() => (root.value?.author_avatar ? avatarSrc(avatarKey.value, root.value.author_avatar) : ''))

const excerpt = computed(() => {
  const trimmed = (root.value?.body ?? '').replace(/\n/g, ' ').trim()
  return trimmed.length > 200 ? trimmed.slice(0, 200) + '…' : trimmed
})

const runIcons = {
  running: { icon: Loader2, class: 'text-muted-foreground animate-spin' },
  success: { icon: CheckCircle2, class: 'text-success' },
  error: { icon: XCircle, class: 'text-destructive' },
  cancelled: { icon: MinusCircle, class: 'text-muted-foreground' },
}

const lastRun = computed(() => {
  const run = runsForThread(props.thread.root_id).value[0]
  if (!run) return null
  const status = run.running ? 'running' : run.cancelled ? 'cancelled' : run.exit_code === 0 ? 'success' : 'error'
  return { status, ...runIcons[status] }
})

// Resolved in place (the list shows resolved threads too): the row celebrates, then settles.
const resolvedNow = ref(false)
watch(() => props.thread.resolved, (resolved) => {
  resolvedNow.value = resolved
  if (resolved) setTimeout(() => { resolvedNow.value = false }, 1100)
})

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
    event.preventDefault()
    emit('move', props.index + (event.key === 'ArrowUp' ? -1 : 1))
  } else if (event.key === 'Home' || event.key === 'End') {
    event.preventDefault()
    emit('move', event.key === 'Home' ? 0 : Infinity)
  } else if (event.key === 'Enter') {
    emit('select', props.index)
  }
}
</script>

<template>
  <button
    :id="`thread-item-${index}`"
    role="option"
    :aria-selected="selected"
    :data-root-id="thread.root_id"
    class="relative block w-full text-left border-b border-border focus:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring cursor-pointer"
    :class="[ROW_PAD, rowTone(selected), cascade && 'wow-rise', resolvedNow && 'resolved-in']"
    :style="{ '--i': index }"
    @click="emit('select', index)"
    @keydown="handleKeydown"
  >
    <div class="flex items-start gap-2 min-w-0">
      <div class="flex flex-col items-center shrink-0 gap-0.5 mt-0.5">
        <img
          v-if="avatar"
          :src="avatar"
          :alt="root?.author_login"
          class="w-5 h-5 rounded-full bg-muted"
          @error="handleAvatarError(avatarKey, root?.author_avatar ?? '')"
        />
        <span
          v-else
          class="w-5 h-5 rounded-full bg-background/95 border border-border text-[0.625rem] font-semibold text-foreground inline-flex items-center justify-center shadow-sm"
          :title="root?.author_login ?? 'Unknown'"
          aria-hidden="true"
        >
          {{ avatarInitial(root?.author_login ?? '') }}
        </span>
        <!-- Last run of the thread; one cell, so a new status crossfades over the old one. -->
        <span class="grid size-3">
          <Transition v-bind="scaleIn">
            <component :is="lastRun.icon" v-if="lastRun" :key="lastRun.status" class="size-3 [grid-area:1/1]" :class="lastRun.class" />
          </Transition>
        </span>
      </div>
      <div class="min-w-0 flex-1 pr-2">
        <!-- Fixed height: the Resolved badge is the tallest item and must not grow the row when it comes in. -->
        <div class="flex h-6 items-center gap-2 min-w-0">
          <span class="font-medium text-sm truncate max-w-[120px]">
            {{ root?.author_login ?? 'Unknown' }}
          </span>
          <span class="flex-1" />
          <!-- transition-none: the row's highlight is instant, and so is the badge that follows it. -->
          <Badge
            variant="secondary"
            :class="[
              'text-[0.625rem] font-normal shrink-0 border transition-none',
              selected
                ? 'bg-background/90 border-border text-foreground'
                : 'bg-muted border-transparent text-muted-foreground',
            ]"
          >
            {{ reviewLabel }}
          </Badge>
          <Transition v-bind="collapseX('-ml-2!')">
            <span v-if="thread.resolved" class="shrink-0" :class="collapsibleX">
              <span class="flex min-w-0">
                <Badge variant="outline" class="text-muted-foreground border-muted-foreground/40"><DrawnCheck /> Resolved</Badge>
              </span>
            </span>
          </Transition>
        </div>
        <!-- Here and not with the badges above: a third badge there squeezes out the author name. -->
        <div class="flex items-center gap-1.5 text-xs text-muted-foreground min-w-0">
          <span class="truncate">{{ thread.path }}<span v-if="thread.line" class="text-muted-foreground/70">:{{ thread.line }}</span></span>
          <span v-if="thread.outdated" class="shrink-0 rounded border border-muted-foreground/40 px-1 text-[0.625rem] leading-3.5">Outdated</span>
          <Transition v-bind="scaleIn">
            <span v-if="proposed" class="shrink-0 rounded border border-info/40 px-1 text-[0.625rem] leading-3.5 text-info">Proposed reply</span>
          </Transition>
        </div>
        <!-- Two lines reserved: an edited comment must not change the height of its row and move the rows below. -->
        <p class="text-xs text-muted-foreground mt-0.5 min-h-8 line-clamp-2">
          {{ excerpt }}
        </p>
      </div>
    </div>
    <!-- Always in the row, shown by the classes below: a row that is leaving is no longer rendered, so nothing can be added to it then. -->
    <span aria-hidden="true" class="resolve-fx pointer-events-none absolute inset-0 hidden items-center justify-end pr-4 wow-sheen">
      <span class="relative grid size-9 place-items-center rounded-full bg-background/85 text-wow-2 wow-ring"><DrawnCheck class="size-6" /></span>
    </span>
  </button>
</template>

<style scoped>
.resolved-in .resolve-fx,
.resolved-out .resolve-fx {
  display: flex;
}
.resolve-fx::after {
  animation-duration: 500ms;
  animation-delay: 0ms;
}
.resolved-in .resolve-fx {
  animation: resolve-fx-fade 1100ms var(--ease-out) both;
}
/* Overrides the list's fade: the row holds while the check draws, then is swept away. */
.resolved-out {
  z-index: 1;
  transition: none;
  animation: resolved-out 800ms var(--ease-out) both;
}
@keyframes resolve-fx-fade {
  0%, 70% { opacity: 1; }
  100% { opacity: 0; }
}
@keyframes resolved-out {
  0% { opacity: 1; transform: none; }
  12%, 55% { opacity: 1; transform: scale(1.03); }
  100% { opacity: 0; transform: translateX(70%) scale(0.92); }
}
</style>
