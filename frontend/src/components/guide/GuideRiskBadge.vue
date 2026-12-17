<script setup lang="ts">
import { Badge } from '@/components/ui/badge'

defineProps<{ risk?: string }>()

const TONE: Record<string, string> = {
  low: 'border-success/40 text-success',
  medium: 'border-warning/40 text-warning',
  high: 'border-destructive/40 text-destructive',
}
</script>

<template>
  <Badge v-if="risk" variant="outline" :class="TONE[risk]">{{ risk }} risk</Badge>
</template>
