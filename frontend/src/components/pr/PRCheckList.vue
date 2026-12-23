<script setup lang="ts">
import { computed } from 'vue'
import { CircleCheck, CircleDot, CircleMinus, CircleX } from '@lucide/vue'
import type * as model from '@/types/model'

/** Every check of a pull request with what it came to: failed ones first, then running, passed and skipped. */
const props = defineProps<{ checks: model.PRChecks; prUrl?: string }>()

const RESULTS = [
  { result: 'failed', icon: CircleX, tone: 'text-danger' },
  { result: 'pending', icon: CircleDot, tone: 'text-warning' },
  { result: 'passed', icon: CircleCheck, tone: 'text-success' },
  { result: 'skipped', icon: CircleMinus, tone: 'text-muted-foreground' },
]
const rows = computed(() => RESULTS.flatMap((r) => (props.checks.runs ?? []).filter((c) => c.result === r.result).map((check) => ({ ...r, check }))))
const more = computed(() => props.checks.total - rows.value.length)

const LABELS: Record<string, string> = { success: 'passed', failure: 'failed' }
const stateLabel = (state: string) => LABELS[state] ?? state.replaceAll('_', ' ')
</script>

<template>
  <ul class="divide-y divide-border">
    <li v-for="({ check, icon, tone }, i) in rows" :key="i" class="flex items-center gap-2 py-1.5">
      <component :is="icon" class="size-3.5 shrink-0" :class="tone" aria-hidden="true" />
      <a v-if="check.url" :href="check.url" data-vim-item class="min-w-0 truncate underline-offset-4 hover:underline max-md:py-1.5" :title="check.name">{{ check.name }}</a>
      <span v-else class="min-w-0 truncate" :title="check.name">{{ check.name }}</span>
      <span class="ml-auto shrink-0 pl-2 text-xs first-letter:uppercase" :class="check.result === 'failed' ? tone : 'text-muted-foreground'">{{ stateLabel(check.state) }}</span>
    </li>
    <li v-if="more > 0" class="py-1.5 text-xs text-muted-foreground">
      <a v-if="prUrl" :href="`${prUrl}/checks`" data-vim-item class="underline underline-offset-4">{{ more }} more on GitHub</a>
      <template v-else>{{ more }} more on GitHub</template>
    </li>
  </ul>
</template>
