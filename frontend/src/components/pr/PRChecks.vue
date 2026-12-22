<script setup lang="ts">
import { computed } from 'vue'
import { CircleCheck, CircleDot, CircleX } from '@lucide/vue'
import { checksLabel } from '@/lib/pr/checks'
import type * as model from '@/types/model'

/** A pull request's checks as an icon, with the number that failed; nothing for one without checks. */
const props = defineProps<{
  checks?: model.PRChecks
  /** For beside the label: no count, tooltip or text of its own. */
  iconOnly?: boolean
}>()

const STATES: Record<string, { icon: typeof CircleCheck; tone: string }> = {
  success: { icon: CircleCheck, tone: 'text-success' },
  failure: { icon: CircleX, tone: 'text-danger' },
  pending: { icon: CircleDot, tone: 'text-warning' },
}
const shown = computed(() => (props.checks ? STATES[props.checks.state] : undefined))
</script>

<template>
  <span v-if="checks && shown" class="inline-flex items-center gap-1 text-xs tabular-nums" :class="shown.tone" :title="iconOnly ? undefined : checksLabel(checks)">
    <component :is="shown.icon" class="size-3.5 shrink-0" aria-hidden="true" />
    <template v-if="!iconOnly">
      <span v-if="checks.failed" aria-hidden="true">{{ checks.failed }}</span>
      <span class="sr-only">{{ checksLabel(checks) }}</span>
    </template>
  </span>
</template>
