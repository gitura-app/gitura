<script setup lang="ts">
import { Badge } from '@/components/ui/badge'

defineProps<{ risk?: string }>()

const TONE: Record<string, string> = {
  low: 'border-success/40 text-success',
  medium: 'border-warning/40 text-warning',
  high: 'border-rose-500/40 text-rose-700 dark:text-rose-300',
}
</script>

<template>
  <Badge v-if="risk" variant="outline" :class="TONE[risk]">{{ risk }} risk</Badge>
</template>
