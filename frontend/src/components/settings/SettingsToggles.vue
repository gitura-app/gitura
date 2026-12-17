<script setup lang="ts">
import { Switch } from '@/components/ui/switch'
import { serverBuild } from '@/lib/platform/serverBuild'
import { TOGGLES, TOGGLE_SECTIONS, setToggle, toggleLock, useToggles, type ToggleId } from '@/composables/useToggles'
import { card, fade, ring, row } from './styles'

const props = defineProps<{ section: keyof typeof TOGGLE_SECTIONS; bursts: Record<string, number> }>()
const emit = defineEmits<{ burst: [key: string] }>()

const { toggles } = useToggles()
const onDesktop = !serverBuild()
// Only the desktop runs commands.
const sectionToggles = TOGGLES.filter((t) => t.section === props.section && (onDesktop || t.id !== 'notify_run'))

async function saveToggle(id: ToggleId, value: boolean): Promise<void> {
  await setToggle(id, value)
  // A failed save has put the old value back.
  if (toggles.value[id] === value) emit('burst', id)
}
</script>

<template>
  <ul :class="card">
    <li v-for="(t, i) in sectionToggles" :key="t.id" :class="[row, 'wow-rise']" :style="{ '--i': i }">
      <div class="min-w-0 flex-1">
        <p :id="`toggle-${t.id}-label`" class="text-sm font-medium">{{ t.label }}</p>
        <p class="grid text-xs text-muted-foreground">
          <Transition v-bind="fade">
            <span :key="toggleLock(t.id) || t.hint" class="col-start-1 row-start-1">{{ toggleLock(t.id) || t.hint }}</span>
          </Transition>
        </p>
      </div>
      <span class="relative inline-flex shrink-0 rounded-full">
        <Switch
          :model-value="toggles[t.id]"
          :disabled="!!toggleLock(t.id)"
          :aria-labelledby="`toggle-${t.id}-label`"
          @update:model-value="saveToggle(t.id, $event)"
        />
        <span v-if="bursts[t.id]" :key="bursts[t.id]" :class="ring" aria-hidden="true" />
      </span>
    </li>
  </ul>
</template>
