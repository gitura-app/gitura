import { nextTick, onScopeDispose } from 'vue'
import { KEYBINDING_ACTIONS, SEQUENCE_WAIT, strokeOf, useKeybindings, type KeybindingAction } from './useKeybindings'

export const TYPING = 'input, textarea, select, [contenteditable=""], [contenteditable="true"]'
const MODIFIERS = ['Shift', 'Control', 'Alt', 'Meta']
/** A binding whose first key is held with Ctrl, Alt or Meta, so it types nothing. */
const HELD = /^(Shift\+)?(Ctrl|Alt|Meta)\+/

type Handlers = Partial<Record<KeybindingAction, (event: KeyboardEvent) => unknown>>
interface Options {
  active?: () => boolean
  /** Also fires while focus is in a dialog. */
  overDialogs?: boolean
}
type Layer = { handlers: Handlers } & Options

const layers = new Set<Layer>()

let pending = ''
let count = ''
let lastAt = 0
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

function onKeydown(event: KeyboardEvent): void {
  if (event.defaultPrevented || MODIFIERS.includes(event.key)) return
  const keys = useKeybindings().bindings.value
  const focus = document.activeElement
  const typing = !!focus?.closest(TYPING)
  const dialog = !!focus?.closest('[role="dialog"]')
  const menu = !!focus?.closest('[role="menu"]')
  const handlersOf = (id: KeybindingAction) =>
    [...layers].flatMap((l) => {
      const run = l.handlers[id]
      return run && (l.active?.() ?? true) && (l.overDialogs || !dialog) ? [run] : []
    })
  const usable = KEYBINDING_ACTIONS.filter(({ id }) => {
    if (!keys[id] || !handlersOf(id).length) return false
    if (id === 'vimLeave') return typing
    // Ctrl+H, Ctrl+U and the like edit text, and a simulated key is already the work of a vim action.
    if (id.startsWith('vim')) return !typing && !menu && !simulating
    return HELD.test(keys[id]) || !(typing || menu)
  })

  if (event.timeStamp - lastAt > SEQUENCE_WAIT) pending = count = ''
  lastAt = event.timeStamp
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
      void repeat(handlersOf(action.id), event, times)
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
    count = (count + stroke).slice(-2)
    return
  }
  count = ''
}

async function repeat(handlers: ((event: KeyboardEvent) => unknown)[], event: KeyboardEvent, times: number): Promise<void> {
  for (let i = 0; i < times; i++) {
    await Promise.all(handlers.map((run) => run(event)))
    // The next step starts from what this one put on screen.
    if (times > 1) await nextTick()
  }
}

/**
 * Runs `handlers` on their actions' keys from Settings → Keybindings while `active`, until the calling scope ends.
 * Any action may have a single key, one held with Ctrl, Alt or Meta, or several keys in a row, and a motion takes a
 * count (`3j`). Plain keys are ignored in text fields and menus. When actions share a key, the first in KEYBINDING_ACTIONS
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
