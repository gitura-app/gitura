<script setup lang="ts">
import { computed } from 'vue'
import { keyLabel } from '@/lib/keyLabel'

/** A muted "<keys> to …" hint; pass several keys for a pair such as previous / next. */
const props = defineProps<{ keys: string | readonly string[] }>()
const labels = computed(() => (typeof props.keys === 'string' ? [props.keys] : props.keys).map(keyLabel))
</script>

<template>
  <span class="text-xs text-muted-foreground"><template v-for="(k, i) in labels" :key="i"><kbd class="font-sans">{{ k }}</kbd>{{ ' ' }}</template><slot /></span>
</template>
