<script setup lang="ts">
import { computed, ref } from 'vue'
import type * as model from '@/types/model'
import { Button } from '@/components/ui/button'
import { PageState } from '@/components/layout'
import CommentSummaryRow from './CommentSummaryRow.vue'
import DrawnCheck from './DrawnCheck.vue'

const props = defineProps<{
  /** The threads the filter lists. */
  threads: model.CommentThreadDTO[]
  /** Threads on the PR under any filter; tells "all resolved" from "none at all". */
  total: number
  currentIndex: number
  showResolved: boolean
  commands: model.CommandDTO[]
  /** PR-wide review numbers, so labels match the Overview and don't shift with filters. */
  reviewNumbers?: model.PROverviewDTO['review_numbers']
  /** The thread being resolved right now: its row leaves with a celebration instead of a fade. */
  resolvingId?: number | null
  /** Threads an agent proposes a reply to, by root ID. */
  proposed?: Set<number>
}>()

const emit = defineEmits<{
  (e: 'select', index: number): void
  (e: 'show-all'): void
  (e: 'ran'): void
}>()

// Rows glide (fade in and out, slide to their new place) only up to this many threads on the PR: every moved row is
// animated on its own, and a filter change dropped frames from about 36 threads up. A longer list cuts, and fades in as
// one block on a filter change: the two classes below are the same fade under two animation names, so switching
// between them replays it without remounting hundreds of rows.
const GLIDE_MAX_THREADS = 30
const rowMotion = computed(() =>
  props.total <= GLIDE_MAX_THREADS
    ? {
        enterActiveClass: 'wow-rise',
        leaveActiveClass: 'absolute transition-opacity duration-fast pointer-events-none',
        leaveToClass: 'opacity-0',
        moveClass: 'transition-transform ease-in-out',
      }
    : {
        css: false,
        class: props.showResolved
          ? 'animate-in fade-in-0 animation-duration-base'
          : 'animate-out fade-out-0 direction-reverse animation-duration-base',
      },
)

// Left on, the opening cascade would replay on every return to this tab: it goes once it has started on screen.
const cascade = ref(true)
// About a screenful: rows further down are out of sight, and a long list must not animate every row at once.
const CASCADE_ROWS = 16
function cascadeStarted(): void {
  setTimeout(() => { cascade.value = false }, 1400)
}

function beforeLeave(row: Element): void {
  if (!props.showResolved && row instanceof HTMLElement && row.dataset.rootId === String(props.resolvingId)) row.classList.add('resolved-out', 'bg-accent')
}

function select(index: number): void {
  emit('select', index)
}

/** Selects and focuses the thread at `target`; Infinity is the last one. */
function move(target: number): void {
  if (target === Infinity) target = props.threads.length - 1
  if (target < 0 || target >= props.threads.length) return
  emit('select', target)
  document.getElementById(`thread-item-${target}`)?.focus()
}

function reviewLabel(thread: model.CommentThreadDTO): string {
  const number = props.reviewNumbers?.[`${thread.review_id}`]
  return number ? `Review ${number}` : 'Single comment'
}
</script>

<template>
  <TransitionGroup
    tag="div"
    role="listbox"
    :aria-activedescendant="threads.length > 0 ? `thread-item-${currentIndex}` : undefined"
    aria-label="Comment threads"
    class="relative h-full overflow-x-hidden overflow-y-auto"
    v-bind="rowMotion"
    @animationstart.once="cascadeStarted"
    @before-leave="beforeLeave"
  >
    <PageState v-if="threads.length === 0" key="empty" class="h-full w-full">
      <template v-if="!showResolved && total > 0">
        <span class="relative grid size-12 place-items-center rounded-full text-wow-2 wow-pop wow-ring"><DrawnCheck ring class="size-10" /></span>
        {{ total === 1 ? 'The only thread is resolved.' : `All ${total} threads are resolved.` }}
        <Button variant="outline" size="xs" @click="emit('show-all')">Show all threads</Button>
      </template>
      <template v-else>No threads to show.</template>
    </PageState>

    <!-- Handlers are passed by reference: an inline arrow would be new on every render and re-render every row. -->
    <CommentSummaryRow
      v-for="(thread, index) in threads"
      :key="thread.root_id"
      :thread="thread"
      :index="index"
      :selected="index === currentIndex"
      :cascade="cascade && index < CASCADE_ROWS"
      :review-label="reviewLabel(thread)"
      :proposed="proposed?.has(thread.root_id)"
      @select="select"
      @move="move"
    />
  </TransitionGroup>
</template>
