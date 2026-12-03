<script setup lang="ts">
import { computed } from 'vue'
import { FolderGit2, GitPullRequest } from '@lucide/vue'
import type * as model from '@/bindings/gitura/internal/model'
import { groupStops } from '@/lib/guide'
import GuideVerdictIcon from './GuideVerdictIcon.vue'
import GuideRiskBadge from './GuideRiskBadge.vue'

const props = defineProps<{ stops: model.GuideStop[]; current?: number }>()
const emit = defineEmits<{ (e: 'select', index: number): void }>()

const groups = computed(() => groupStops(props.stops))
</script>

<template>
  <div class="space-y-4">
    <section v-for="g in groups" :key="g.group">
      <h3 v-if="g.group" class="mb-1 text-xs font-medium uppercase tracking-wide text-muted-foreground">{{ g.group }}</h3>
      <ol class="divide-y divide-border rounded-md border border-border">
        <li v-for="{ stop, index } in g.stops" :key="stop.id">
          <button
            type="button"
            data-vim-item
            class="flex w-full items-center gap-3 px-3 py-2 text-left text-sm transition-colors duration-fast hover:bg-accent"
            :class="index === current && 'bg-accent'"
            :aria-current="index === current ? 'step' : undefined"
            @click="emit('select', index)"
          >
            <span class="w-5 shrink-0 text-right text-xs tabular-nums text-muted-foreground">{{ index + 1 }}</span>
            <GuideVerdictIcon :verdict="stop.verdict" />
            <span class="min-w-0 flex-1 truncate">{{ stop.title }}</span>
            <span class="flex shrink-0 items-center gap-1 font-mono text-xs text-muted-foreground">
              <GitPullRequest v-if="stop.pr" class="size-3.5" aria-hidden="true" />
              <FolderGit2 v-else class="size-3.5" aria-hidden="true" />
              {{ stop.pr ?? stop.local?.repo ?? stop.local?.path }}
            </span>
            <GuideRiskBadge :risk="stop.risk" />
          </button>
        </li>
      </ol>
    </section>
  </div>
</template>
