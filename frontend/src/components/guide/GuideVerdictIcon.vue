<script setup lang="ts">
import { computed } from 'vue'
import { CircleCheck, CircleDashed, CircleSlash, MessageCircle, CircleX } from '@lucide/vue'
import { scaleIn } from '@/components/motion/motion'
import { VERDICT_LABELS, type StopVerdict } from '@/lib/guide'

const props = defineProps<{ verdict?: string }>()

const ICONS = {
  approve: { icon: CircleCheck, class: 'text-emerald-500' },
  comment: { icon: MessageCircle, class: 'text-sky-500' },
  request_changes: { icon: CircleX, class: 'text-rose-500' },
  skip: { icon: CircleSlash, class: 'text-muted-foreground' },
}
const shown = computed(() => ICONS[props.verdict as keyof typeof ICONS] ?? { icon: CircleDashed, class: 'text-muted-foreground/60' })
const label = computed(() => VERDICT_LABELS[props.verdict as Exclude<StopVerdict, ''>] ?? 'Not reviewed')
</script>

<template>
  <!-- A changed verdict crossfades its icon in place. -->
  <span class="inline-grid size-4 shrink-0 *:[grid-area:1/1]" role="img" :aria-label="label">
    <Transition v-bind="scaleIn">
      <component :is="shown.icon" :key="verdict ?? ''" class="size-4" :class="shown.class" aria-hidden="true" />
    </Transition>
  </span>
</template>
