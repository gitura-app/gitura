<script setup lang="ts">
import { Badge } from '@/components/ui/badge'

defineProps<{ risk?: string }>()

const TONE: Record<string, string> = {
  low: 'border-emerald-500/40 text-emerald-700 dark:text-emerald-300',
  medium: 'border-amber-500/40 text-amber-700 dark:text-amber-300',
  high: 'border-rose-500/40 text-rose-700 dark:text-rose-300',
}
</script>

<template>
  <Badge v-if="risk" variant="outline" :class="TONE[risk]">{{ risk }} risk</Badge>
</template>
