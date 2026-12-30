<script setup lang="ts">
// What a row of a stack shows; the list it is in supplies the element around it.
import PRStateBadge from '@/components/pr/PRStateBadge.vue'
import type * as model from '@/types/model'

defineProps<{ item: model.StackedPR; current: boolean }>()
</script>

<template>
  <span class="shrink-0 font-mono text-muted-foreground">#{{ item.number }}</span>
  <span class="min-w-0 flex-1 truncate" :title="item.title">{{ item.title }}</span>
  <PRStateBadge v-if="item.state !== 'open' || item.is_draft" :state="item.state" :is-draft="item.is_draft" />
  <span v-if="current" class="shrink-0 text-muted-foreground">This one</span>
</template>
