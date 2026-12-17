<script lang="ts">
import { ref } from 'vue'
import { SEQUENCE_WAIT, bindKey, keyFor, kindOf, setBinding, useKeybindings, type KeybindingAction } from '@/composables/useKeybindings'

export function useSettingsKeybindings(burst: (key: string) => void) {
  const { reset: resetBindings } = useKeybindings()
  const recording = ref<KeybindingAction | null>(null)
  const bindError = ref('')

  // The first key of a sequence being recorded; the second must follow within SEQUENCE_WAIT or the first is bound alone.
  const firstStep = ref('')
  let stepTimer: ReturnType<typeof setTimeout> | undefined

  // Counts recordings, so a save that answers after this one ended (or was restarted) leaves the current one alone.
  let session = 0

  function stopRecording(): void {
    clearTimeout(stepTimer)
    firstStep.value = ''
    recording.value = null
    session++
  }

  function startRecording(action: KeybindingAction): void {
    stopRecording()
    recording.value = action
    bindError.value = ''
  }

  function finishRecording(action: KeybindingAction, error: string | null, started: number): void {
    if (started !== session) return
    bindError.value = error ?? ''
    if (error) return
    stopRecording()
    burst(action)
  }

  async function onRecordKeydown(event: KeyboardEvent, action: KeybindingAction): Promise<void> {
    if (recording.value !== action || ['Shift', 'Control', 'Alt', 'Meta', 'Tab'].includes(event.key)) return
    event.preventDefault()
    event.stopPropagation()
    const started = session
    // Escape is the leave key's default, so there it binds; elsewhere it cancels.
    if (event.key === 'Escape' && kindOf(action) !== 'leave') {
      bindError.value = ''
      return stopRecording()
    }
    if (event.key === 'Backspace') return finishRecording(action, await setBinding(action, ''), started)
    if (kindOf(action) !== 'sequence') return finishRecording(action, await bindKey(action, event), started)
    const step = keyFor(action, event)
    if (typeof step !== 'string') {
      bindError.value = step.error
      return
    }
    clearTimeout(stepTimer)
    if (firstStep.value) {
      const first = firstStep.value
      firstStep.value = ''
      return finishRecording(action, await setBinding(action, `${first} ${step}`), started)
    }
    firstStep.value = step
    stepTimer = setTimeout(async () => {
      firstStep.value = ''
      finishRecording(action, await setBinding(action, step), started)
    }, SEQUENCE_WAIT)
  }

  async function handleResetBindings(): Promise<void> {
    bindError.value = (await resetBindings()) ?? ''
  }

  return { recording, bindError, firstStep, stopRecording, startRecording, onRecordKeydown, handleResetBindings }
}

export type SettingsKeybindingsState = ReturnType<typeof useSettingsKeybindings>
</script>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { useToggles } from '@/composables/useToggles'
import { KEYBINDING_ACTIONS, keyLabel } from '@/composables/useKeybindings'
import SettingsToggles from './SettingsToggles.vue'
import { alarm, card, fade, ring, row } from './styles'

const props = defineProps<{ state: SettingsKeybindingsState; bursts: Record<string, number> }>()
const emit = defineEmits<{ burst: [key: string] }>()
const { recording, bindError, firstStep, stopRecording, startRecording, onRecordKeydown } = props.state
const { bindings } = useKeybindings()
const { toggles } = useToggles()

const SHORTCUT_GROUPS = [
  { label: 'Shortcuts', actions: KEYBINDING_ACTIONS.filter((a) => a.view !== 'Vim') },
  { label: 'Vim keys', actions: KEYBINDING_ACTIONS.filter((a) => a.view === 'Vim') },
]
</script>

<template>
  <p class="text-xs text-muted-foreground">Click a shortcut, then press the new key. Escape cancels; Backspace removes the shortcut.</p>
  <template v-for="(group, g) in SHORTCUT_GROUPS" :key="group.label">
    <div v-if="g > 0" class="space-y-3 pt-3">
      <SettingsToggles section="keybindings" :bursts="bursts" @burst="emit('burst', $event)" />
      <p class="text-xs text-muted-foreground">Most take one key or two in a row, like g g. A shortcut above that uses the same key takes its place.</p>
    </div>
    <ul :class="[card, g > 0 && !toggles.vim_keys && 'opacity-50']" :aria-label="group.label">
      <li v-for="(action, i) in group.actions" :key="action.id" :class="[row, 'wow-rise py-2.5']" :style="{ '--i': Math.min(i, 8) }">
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium">{{ action.label }}</p>
          <p v-if="action.view !== 'Vim'" class="text-xs text-muted-foreground">{{ action.view }}</p>
        </div>
        <Button
          variant="outline"
          size="xs"
          class="relative grid min-w-24 justify-items-center font-mono"
          :class="recording === action.id && 'wow-glow'"
          :aria-label="`Change shortcut for ${action.label}`"
          @click="startRecording(action.id)"
          @keydown="onRecordKeydown($event, action.id)"
          @blur="recording === action.id && stopRecording()"
        >
          <!-- Both labels share one cell, so the button keeps one width while they crossfade. -->
          <Transition v-bind="fade">
            <span
              :key="bindings[action.id]"
              class="col-start-1 row-start-1 transition-[opacity,visibility] duration-fast"
              :class="recording === action.id && 'invisible opacity-0'"
            >{{ keyLabel(bindings[action.id]) || 'None' }}</span>
          </Transition>
          <span
            class="col-start-1 row-start-1 transition-[opacity,visibility] duration-fast"
            :class="recording !== action.id && 'invisible opacity-0'"
          >{{ recording === action.id && firstStep ? `${keyLabel(firstStep)} …` : 'Press a key…' }}</span>
          <span v-if="bursts[action.id]" :key="bursts[action.id]" :class="ring" aria-hidden="true" />
        </Button>
      </li>
    </ul>
    <Transition v-bind="alarm">
      <p v-if="bindError && (recording ? group.actions.some((a) => a.id === recording) : g === 0)" class="text-xs text-destructive" role="alert">{{ bindError }}</p>
    </Transition>
  </template>
</template>
