<script lang="ts">
import { ref } from 'vue'
import { SEQUENCE_WAIT, keyFor, setBinding, useKeybindings, type KeybindingAction } from '@/composables/useKeybindings'

export function useSettingsKeybindings(burst: (key: string) => void) {
  const { reset: resetBindings } = useKeybindings()
  const recording = ref<KeybindingAction | null>(null)
  const bindError = ref('')

  // The keys recorded so far, saved once none follows within SEQUENCE_WAIT.
  const steps = ref('')
  let stepTimer: ReturnType<typeof setTimeout> | undefined

  // Counts recordings, so a save that answers after this one ended (or was restarted) leaves the current one alone.
  let session = 0

  function stopRecording(): void {
    clearTimeout(stepTimer)
    steps.value = ''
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

  function cancelRecording(): void {
    bindError.value = ''
    stopRecording()
  }

  async function acceptRecording(): Promise<void> {
    const [action, keys, started] = [recording.value, steps.value, session]
    if (!action || !keys) return
    clearTimeout(stepTimer)
    steps.value = ''
    finishRecording(action, await setBinding(action, keys), started)
  }

  async function onRecordKeydown(event: KeyboardEvent, action: KeybindingAction): Promise<void> {
    if (recording.value !== action || ['Shift', 'Control', 'Alt', 'Meta'].includes(event.key)) return
    // On its way to Cancel or Save, which then decide.
    if (event.key === 'Tab') return clearTimeout(stepTimer)
    event.preventDefault()
    event.stopPropagation()
    if (event.repeat) return
    const started = session
    // Escape is the leave key's default, so there it binds; elsewhere it cancels.
    if (event.key === 'Escape' && action !== 'vimLeave') return cancelRecording()
    if (event.key === 'Backspace') {
      clearTimeout(stepTimer)
      steps.value = ''
      return finishRecording(action, await setBinding(action, ''), started)
    }
    const step = keyFor(action, event)
    if (typeof step !== 'string') {
      bindError.value = step.error
      return
    }
    steps.value = [steps.value, step].filter(Boolean).join(' ')
    if (action === 'vimLeave') return acceptRecording()
    clearTimeout(stepTimer)
    stepTimer = setTimeout(acceptRecording, SEQUENCE_WAIT)
  }

  async function handleResetBindings(): Promise<void> {
    bindError.value = (await resetBindings()) ?? ''
  }

  return { recording, bindError, steps, stopRecording, startRecording, cancelRecording, acceptRecording, onRecordKeydown, handleResetBindings }
}

export type SettingsKeybindingsState = ReturnType<typeof useSettingsKeybindings>
</script>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { SectionHeading } from '@/components/layout'
import { KEYBINDING_ACTIONS, keyLabel } from '@/composables/useKeybindings'
import { alarm, card, fade, ring, row } from './styles'

const props = defineProps<{ state: SettingsKeybindingsState; bursts: Record<string, number> }>()
const { recording, bindError, steps, stopRecording, startRecording, cancelRecording, acceptRecording, onRecordKeydown } = props.state
const { bindings } = useKeybindings()

const SHORTCUT_GROUPS = [
  { label: 'Shortcuts', actions: KEYBINDING_ACTIONS.filter((a) => !a.id.startsWith('vim')) },
  { label: 'Moving around', actions: KEYBINDING_ACTIONS.filter((a) => a.id.startsWith('vim')) },
]

function onRowFocusout(event: FocusEvent, action: KeybindingAction): void {
  const to = event.relatedTarget
  if (recording.value !== action || (to instanceof Node && event.currentTarget instanceof Node && event.currentTarget.contains(to))) return
  stopRecording()
}

/** Ends the recording from Cancel or Save, which then disappear, so focus goes back to the shortcut first. */
function endWith(end: () => unknown, event: Event): void {
  if (event.currentTarget instanceof Element) event.currentTarget.closest('li')?.querySelector<HTMLElement>('[data-shortcut]')?.focus()
  void end()
}
</script>

<template>
  <p class="text-xs text-muted-foreground">Click a shortcut, then press one key, or several in a row like g g. It saves when you pause. Escape cancels; Backspace removes the shortcut.</p>
  <template v-for="(group, g) in SHORTCUT_GROUPS" :key="group.label">
    <SectionHeading :class="g > 0 && 'pt-3'">{{ group.label }}</SectionHeading>
    <p v-if="g > 0" class="text-xs text-muted-foreground">Type a number first to repeat a move: 3j goes down three rows.</p>
    <ul :class="card" :aria-label="group.label">
      <li v-for="(action, i) in group.actions" :key="action.id" :class="[row, 'wow-rise py-2.5']" :style="{ '--i': Math.min(i, 8) }" @focusout="onRowFocusout($event, action.id)">
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium">{{ action.label }}</p>
          <p class="text-xs text-muted-foreground">{{ action.view }}</p>
        </div>
        <Button
          data-shortcut
          variant="outline"
          size="xs"
          class="relative order-last grid min-w-24 justify-items-center font-mono"
          :class="recording === action.id && 'wow-glow'"
          :aria-label="`Change shortcut for ${action.label}`"
          @click="startRecording(action.id)"
          @keydown="onRecordKeydown($event, action.id)"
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
          >{{ recording === action.id && steps ? `${keyLabel(steps)} …` : 'Press a key…' }}</span>
          <span v-if="bursts[action.id]" :key="bursts[action.id]" :class="ring" aria-hidden="true" />
        </Button>
        <!-- After the shortcut, so Tab reaches them. Pressing one with the mouse leaves focus on the shortcut, or the recording would end first. -->
        <span v-if="recording === action.id" class="flex shrink-0 gap-1 animate-in fade-in-0" @mousedown.prevent>
          <Button variant="ghost" size="xs" @click="endWith(cancelRecording, $event)" @keydown.esc.stop.prevent="endWith(cancelRecording, $event)">Cancel</Button>
          <Button size="xs" :disabled="!steps" @click="endWith(acceptRecording, $event)" @keydown.esc.stop.prevent="endWith(cancelRecording, $event)">Save</Button>
        </span>
      </li>
    </ul>
    <Transition v-bind="alarm">
      <p v-if="bindError && (recording ? group.actions.some((a) => a.id === recording) : g === 0)" class="text-xs text-destructive" role="alert">{{ bindError }}</p>
    </Transition>
  </template>
</template>
