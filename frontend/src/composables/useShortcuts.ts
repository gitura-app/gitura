import { nextTick, onScopeDispose } from 'vue'
import { KEYBINDING_ACTIONS, SEQUENCE_WAIT, strokeOf, useKeybindings, type KeybindingAction } from './useKeybindings'

export const TYPING = 'input, textarea, select, [contenteditable=""], [contenteditable="true"]'
const MODIFIERS = ['Shift', 'Control', 'Alt', 'Meta']
/** A binding whose first key is held with Ctrl, Alt or Meta, so it types nothing. */
const HELD = /^(Shift\+)?(Ctrl|Alt|Meta)\+/
const MAX_COUNT = 99

type Handlers = Partial<Record<KeybindingAction, (event: KeyboardEvent) => unknown>>
interface Options {
  active?: () => boolean
  overDialogs?: boolean
}
type Layer = { handlers: Handlers } & Options

const layers = new Set<Layer>()

let pending = ''
let count = ''
let lastAt = 0
let lastFocus: Element | null = null
let simulating = false

/** Presses `key` on `el` as the widgets there expect; true when one of them, or a shortcut on that key, handled it. */
export function simulateKey(el: Element, key: string): boolean {
  simulating = true
  try {
    return !el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  } finally {
    simulating = false
  }
}

const inDialog = (): boolean => !!document.activeElement?.closest('[role="dialog"]')
const listening = (l: Layer): boolean => layers.has(l) && (l.active?.() ?? true) && (!!l.overDialogs || !inDialog())
const layersFor = (id: KeybindingAction): Layer[] => [...layers].filter((l) => l.handlers[id] && listening(l))

function onKeydown(event: KeyboardEvent): void {
  if (event.defaultPrevented || MODIFIERS.includes(event.key)) return
  const keys = useKeybindings().bindings.value
  const focus = document.activeElement
  const typing = !!focus?.closest(TYPING)
  const menu = !!focus?.closest('[role="menu"]')
  const usable = KEYBINDING_ACTIONS.filter(({ id }) => {
    if (!keys[id] || !layersFor(id).length) return false
    if (id === 'vimLeave') return typing
    // Ctrl+H, Ctrl+U and the like edit text, and a simulated key is already the work of a vim action.
    if (id.startsWith('vim')) return !typing && !menu && !simulating
    return HELD.test(keys[id]) || !(typing || menu)
  })

  // Keys begun elsewhere don't carry into a field focused since, where the next one is text.
  if (event.timeStamp - lastAt > SEQUENCE_WAIT || focus !== lastFocus) pending = count = ''
  lastAt = event.timeStamp
  lastFocus = focus
  const stroke = strokeOf(event)
  const steps = pending ? [...pending.split(' '), stroke] : [stroke]
  pending = ''
  // Stray first keys don't swallow the ones after them, so each shorter ending is tried too.
  for (const pressed of steps.map((_, i) => steps.slice(i).join(' '))) {
    const action = usable.find(({ id }) => keys[id] === pressed)
    if (action) {
      event.preventDefault()
      const times = 'motion' in action ? Number(count || 1) : 1
      count = ''
      void repeat(action.id, event, times)
      return
    }
    if (usable.some(({ id }) => keys[id].startsWith(`${pressed} `))) {
      event.preventDefault()
      pending = pressed
      return
    }
  }
  if (!typing && !menu && !simulating && /^\d$/.test(stroke) && (count || stroke !== '0')) {
    event.preventDefault()
    count = String(Math.min(Number(count + stroke), MAX_COUNT))
    return
  }
  count = ''
}

async function repeat(id: KeybindingAction, event: KeyboardEvent, times: number): Promise<void> {
  const started = layersFor(id)
  for (let i = 0; i < times; i++) {
    // The user may have left the view while the last step loaded.
    const still = started.filter(listening)
    if (!still.length) return
    await Promise.all(still.map((l) => l.handlers[id]?.(event)))
    // The next step starts from what this one put on screen.
    if (times > 1) await nextTick()
  }
}

/**
 * Runs `handlers` on their actions' keys from Settings → Keybindings while `active`, until the calling scope ends.
 * Any action may have a single key, one held with Ctrl, Alt or Meta, or several keys in a row, and a motion takes a
 * count up to 99 (`3j`). Plain keys are ignored in text fields and menus. When actions share a key, the first in KEYBINDING_ACTIONS
 * that has an active handler runs, with every active handler it has.
 */
export function useShortcuts(handlers: Handlers, options: Options = {}): void {
  const layer: Layer = { handlers, ...options }
  if (!layers.size) window.addEventListener('keydown', onKeydown)
  layers.add(layer)
  onScopeDispose(() => {
    layers.delete(layer)
    if (!layers.size) window.removeEventListener('keydown', onKeydown)
  })
}
