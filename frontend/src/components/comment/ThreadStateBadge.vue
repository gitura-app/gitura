<script setup lang="ts">
import { Badge } from '@/components/ui/badge'
import DrawnCheck from './DrawnCheck.vue'

/** Marks a review thread as resolved or outdated. */
defineProps<{ state: 'resolved' | 'outdated' }>()
</script>

<template>
  <Badge variant="outline" size="sm" class="border-muted-foreground/40 text-muted-foreground">
    <template v-if="state === 'resolved'"><DrawnCheck /> Resolved</template>
    <template v-else>Outdated</template>
  </Badge>
</template>
