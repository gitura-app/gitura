<script setup lang="ts">
import { GitPullRequest, GitPullRequestDraft, CornerDownRight, EyeOff } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { formatAge } from '@/lib/time'
import { prKey } from '@/lib/pr/prKey'
import type * as model from '@/types/model'

defineProps<{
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
}>()

const emit = defineEmits<{
  (e: 'open'): void
  (e: 'ignore', anchor: HTMLElement): void
  (e: 'ring-done'): void
}>()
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
    <button
      data-vim-item
      class="relative w-full text-left flex items-start gap-3 py-2.5 pr-10 pl-[calc(0.75rem+var(--indent)*1.75rem)] max-md:pl-[calc(0.75rem+var(--indent)*0.75rem)] transition-[scale,translate,padding] duration-fast hover:translate-x-[calc(var(--px,0)*1rem)] hover:scale-[1.012] hover:duration-slower hover:ease-spring active:scale-[0.985] active:duration-faster focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring cursor-pointer"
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
  </li>
</template>
