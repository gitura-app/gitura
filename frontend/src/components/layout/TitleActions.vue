<script setup lang="ts">
import { onActivated, onDeactivated, ref } from 'vue'

/** Page actions shown in the title strip: on its right, or with `pr` next to the pull request title. */
withDefaults(defineProps<{ pr?: boolean }>(), { pr: false })

// A page kept alive in the background must not leave its actions in the strip.
const active = ref(true)
onActivated(() => (active.value = true))
onDeactivated(() => (active.value = false))
</script>

<template>
  <!-- The strip fades in each direct child, so put the actions here unwrapped. -->
  <Teleport v-if="active" defer :to="pr ? '#title-strip-pr-actions' : '#title-strip-actions'"><slot /></Teleport>
</template>
