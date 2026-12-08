<script setup lang="ts">
/** The small uppercase heading over a section of a page or panel. */
withDefaults(defineProps<{ as?: string }>(), { as: 'h3' })
</script>

<template>
  <component :is="as" class="text-xs font-medium uppercase tracking-wide text-muted-foreground"><slot /></component>
</template>
