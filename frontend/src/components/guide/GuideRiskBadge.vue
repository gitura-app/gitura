<script setup lang="ts">
import { Badge } from '@/components/ui/badge'

defineProps<{ risk?: string }>()

const TONE: Record<string, string> = {
  low: 'border-success/40 text-success',
  medium: 'border-warning/40 text-warning',
  high: 'border-danger/40 text-danger',
}
</script>

<template>
  <Badge v-if="risk" variant="outline" :class="TONE[risk]">{{ risk.charAt(0).toUpperCase() + risk.slice(1) }} risk</Badge>
</template>
