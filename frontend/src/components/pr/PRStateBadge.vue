<script setup lang="ts">
import { Badge } from '@/components/ui/badge'
defineProps<{ state?: string; isDraft?: boolean }>()
</script>

<template>
  <Badge
    v-if="state === 'merged'"
    class="shrink-0 bg-violet-500/15 text-violet-700 dark:text-violet-300 border-violet-500/30"
  >Merged</Badge>
  <Badge v-else-if="state === 'closed'" variant="destructive" class="shrink-0">Closed</Badge>
  <Badge v-else-if="isDraft" variant="secondary" class="shrink-0">Draft</Badge>
  <Badge v-else class="shrink-0" variant="success">Open</Badge>
</template>
