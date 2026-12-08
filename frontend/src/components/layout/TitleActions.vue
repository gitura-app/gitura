<script setup lang="ts">
/** Page actions shown in the title strip: on its right, or with `pr` next to the pull request title. */
withDefaults(defineProps<{ pr?: boolean }>(), { pr: false })
</script>

<template>
  <!-- The strip fades in each direct child, so put the actions here unwrapped. -->
  <Teleport defer :to="pr ? '#title-strip-pr-actions' : '#title-strip-actions'"><slot /></Teleport>
</template>
