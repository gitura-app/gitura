<script setup lang="ts">
import { computed } from 'vue'
import { GitPullRequest, GitPullRequestDraft, CornerDownRight, EyeOff, MessageSquare, Sparkles } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import PRChecks from '@/components/pr/PRChecks.vue'
import { formatAge } from '@/lib/time'
import { prKey } from '@/lib/pr/prKey'
import type * as model from '@/types/model'

const props = defineProps<{
  pr: model.PRListItem
  /** Nesting depth in the tree layout; 0 at the top level. */
  depth: number
  /** The PR this one is stacked on, in the tree layout. */
  parent?: model.PRListItem
  index: number
  arriving: boolean
  /** New or changed in the last refresh: a ring bursts from the row once. */
  changed: boolean
  /** The ignore menu is open on this row. */
  menuActive: boolean
  /** Its checks and threads on GitHub, which arrive after the list. */
  status?: model.PRStatus
  /** Replies agents proposed on it that wait on the user. */
  proposals?: number
}>()

const emit = defineEmits<{
  (e: 'open'): void
  (e: 'ignore', anchor: HTMLElement): void
  (e: 'ring-done'): void
}>()

const unresolved = computed(() => `${props.status?.unresolved_count ?? 0}${props.status?.unresolved_capped ? '+' : ''}`)
const unresolvedLabel = computed(() => `${unresolved.value} unresolved ${unresolved.value === '1' ? 'thread' : 'threads'}`)
const proposalsLabel = computed(() => `${props.proposals} proposed ${props.proposals === 1 ? 'reply' : 'replies'}`)
</script>

<template>
  <li
    :data-pr-key="prKey(pr)"
    class="group/row relative hover:z-10"
    :class="[arriving && index < 15 && 'wow-rise', changed && 'z-10 wow-ring']"
    :style="{ '--i': index }"
    @animationend.self="$event.animationName === 'wow-ring' && emit('ring-done')"
  >
    <span
      aria-hidden="true"
      class="pointer-events-none absolute inset-x-1 inset-y-0.5 rounded-md bg-wow-1/5 opacity-0 shadow-lg shadow-wow-1/25 ring-1 ring-wow-1/40 scale-[0.97] transition-[opacity,scale] duration-fast group-hover/row:scale-100 group-hover/row:opacity-100 group-hover/row:duration-slower group-hover/row:ease-spring group-active/row:scale-[0.98]"
    />
    <!-- One box moves the row and its ignore button. The growth stays small: on a wide window it adds up to several pixels a side. -->
    <div class="relative transition-[scale] duration-fast hover:scale-[1.005] hover:duration-slower hover:ease-spring has-[[data-vim-item]:active]:scale-[0.985] has-[[data-vim-item]:active]:duration-faster">
      <button
        data-vim-item
        class="w-full text-left flex items-start gap-3 py-2.5 pr-12 pl-[calc(0.75rem+var(--indent)*1.75rem)] max-md:pl-[calc(0.75rem+var(--indent)*0.75rem)] transition-[padding] duration-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring cursor-pointer"
        :style="{ '--indent': Math.min(Math.max(depth - 1, 0), 5) }"
        @click="emit('open')"
      >
        <CornerDownRight v-if="depth" class="h-4 w-4 mt-0.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        <component
          :is="pr.is_draft ? GitPullRequestDraft : GitPullRequest"
          class="h-4 w-4 mt-0.5 shrink-0 transition-[scale,rotate] duration-fast group-hover/row:scale-125 group-hover/row:-rotate-12 group-hover/row:duration-slower group-hover/row:ease-spring"
          :class="pr.is_draft ? 'text-muted-foreground' : 'text-success'"
          aria-hidden="true"
        />
        <div class="flex-1 min-w-0">
          <div class="flex items-center gap-2 min-w-0">
            <span data-pr-title class="text-sm font-medium truncate" :title="pr.title">{{ pr.title }}</span>
            <span v-if="parent" class="sr-only">, stacked on #{{ parent.number }}</span>
            <Badge v-if="pr.is_draft" variant="secondary" class="shrink-0">
              Draft
            </Badge>
            <!-- On the title's line, so what arrives late takes room from the title and moves no row. -->
            <span class="ml-auto flex shrink-0 items-center gap-2.5 text-xs text-muted-foreground tabular-nums">
              <span v-if="proposals" class="flex animate-in items-center gap-1 text-info fade-in-0" :title="proposalsLabel">
                <Sparkles class="size-3.5" aria-hidden="true" /><span aria-hidden="true">{{ proposals }}</span><span class="sr-only">{{ proposalsLabel }}</span>
              </span>
              <span v-if="status?.unresolved_count" class="flex animate-in items-center gap-1 fade-in-0" :title="unresolvedLabel">
                <MessageSquare class="size-3.5" aria-hidden="true" /><span aria-hidden="true">{{ unresolved }}</span><span class="sr-only">{{ unresolvedLabel }}</span>
              </span>
              <PRChecks :checks="status?.checks" class="animate-in fade-in-0" />
            </span>
          </div>
          <div class="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-xs text-muted-foreground min-w-0">
            <span class="truncate max-w-full" :title="`${pr.owner}/${pr.repo} #${pr.number}`">{{ pr.owner }}/{{ pr.repo }} #{{ pr.number }}</span>
            <span aria-hidden="true">·</span>
            <span class="truncate max-w-full">{{ pr.author_login }}</span>
            <span aria-hidden="true">·</span>
            <time :datetime="pr.updated_at" :title="new Date(pr.updated_at).toLocaleString()">
              updated {{ formatAge(pr.updated_at) }}
            </time>
          </div>
        </div>
      </button>
      <Button
        variant="ghost"
        size="icon-xs"
        class="absolute top-2 right-2 text-muted-foreground opacity-0 transition-opacity hover:text-foreground group-hover/row:opacity-100 focus-visible:opacity-100 max-md:opacity-100"
        :class="menuActive && 'opacity-100'"
        title="Ignore"
        aria-haspopup="menu"
        :aria-expanded="menuActive"
        :aria-label="`Ignore ${prKey(pr)} or its repository`"
        @click="emit('ignore', $event.currentTarget as HTMLElement)"
      >
        <EyeOff class="size-3.5" aria-hidden="true" />
      </Button>
    </div>
  </li>
</template>
