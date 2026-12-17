<script setup lang="ts">
import { computed } from 'vue'
import { FolderGit2, GitPullRequest } from '@lucide/vue'
import type * as model from '@/types/model'
import { groupStops } from '@/lib/agents/guide'
import { ROW_PAD, rowTone } from '@/lib/listRow'
import GuideVerdictIcon from './GuideVerdictIcon.vue'
import GuideRiskBadge from './GuideRiskBadge.vue'
import { SectionHeading } from '@/components/layout'

const props = defineProps<{ stops: model.GuideStop[]; current?: number }>()
const emit = defineEmits<{ (e: 'select', index: number): void }>()

const groups = computed(() => groupStops(props.stops))
</script>

<template>
  <div class="space-y-4">
    <section v-for="g in groups" :key="g.group">
      <SectionHeading v-if="g.group" class="mb-1">{{ g.group }}</SectionHeading>
      <ol class="divide-y divide-border rounded-md border border-border">
        <li v-for="{ stop, index } in g.stops" :key="stop.id">
          <button
            type="button"
            data-vim-item
            class="flex w-full items-center gap-3 text-left text-sm transition-colors duration-fast"
            :class="[ROW_PAD, rowTone(index === current)]"
            :aria-current="index === current ? 'step' : undefined"
            @click="emit('select', index)"
          >
            <span class="w-5 shrink-0 text-right text-xs tabular-nums text-muted-foreground">{{ index + 1 }}</span>
            <GuideVerdictIcon :verdict="stop.verdict" />
            <span class="flex min-w-0 flex-1 items-center gap-3 max-md:flex-col max-md:items-start max-md:gap-0.5">
              <span class="min-w-0 flex-1 truncate max-md:w-full">{{ stop.title }}</span>
              <span class="flex max-w-full shrink-0 items-center gap-1 font-mono text-xs text-muted-foreground">
                <GitPullRequest v-if="stop.pr" class="size-3.5 shrink-0" aria-hidden="true" />
                <FolderGit2 v-else class="size-3.5 shrink-0" aria-hidden="true" />
                <span class="truncate">{{ stop.pr ?? stop.local?.repo ?? stop.local?.path }}</span>
              </span>
            </span>
            <GuideRiskBadge :risk="stop.risk" />
          </button>
        </li>
      </ol>
    </section>
  </div>
</template>
