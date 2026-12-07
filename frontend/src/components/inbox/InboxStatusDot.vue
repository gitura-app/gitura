<script setup lang="ts">
/** An item's status at a glance: only open items are coloured, so they find the eye. */
const props = defineProps<{ status: string }>()
const LABEL: Record<string, string> = { open: 'Open', actioned: 'Sent to the agent', done: 'Done' }
</script>

<template>
  <span
    class="inline-block size-2 shrink-0 rounded-full transition-colors duration-base"
    :class="props.status === 'open' ? 'bg-primary' : props.status === 'actioned' ? 'border border-muted-foreground' : 'bg-transparent'"
    role="img"
    :aria-label="LABEL[props.status] ?? props.status"
    :title="LABEL[props.status] ?? props.status"
  />
</template>
