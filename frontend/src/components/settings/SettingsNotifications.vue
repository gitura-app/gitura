<script setup lang="ts">
import { Switch } from '@/components/ui/switch'
import type { usePush } from '@/composables/usePush'
import SettingsToggles from './SettingsToggles.vue'
import { card, row } from './styles'

defineProps<{ push: ReturnType<typeof usePush> | null; bursts: Record<string, number> }>()
const emit = defineEmits<{ burst: [key: string] }>()
</script>

<template>
  <div v-if="push" :class="card">
    <div :class="[row, 'wow-rise']">
      <div class="min-w-0 flex-1">
        <p id="push-label" class="text-sm font-medium">This browser</p>
        <p class="text-xs text-muted-foreground">{{ push.blocked.value || 'Shows notifications here while no gitura tab is in view.' }}</p>
      </div>
      <Switch :model-value="push.on.value" :disabled="push.disabled.value" aria-labelledby="push-label" @update:model-value="push.setPush($event)" />
    </div>
  </div>
  <SettingsToggles section="notifications" :bursts="bursts" @burst="emit('burst', $event)" />
</template>
