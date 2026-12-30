import { ref } from 'vue'
import { GetKeybindings, SetKeybindings } from '@/api/preferences'
import { errorMessage } from '@/lib/utils'
import { keyLabel, keyTitle } from '@/lib/keyLabel'

/**
 * Every rebindable action, those of one view before those that work anywhere: the first wins a key they share. A
 * `motion` repeats when a count is typed before it. A binding is one key, or several typed in turn, stored space-separated
 * (`g g`); each may be held with modifiers.
 */
export const KEYBINDING_ACTIONS = [
  { id: 'prevFile', label: 'Previous file', view: 'Files', default: '[', motion: true },
  { id: 'nextFile', label: 'Next file', view: 'Files', default: ']', motion: true },
  { id: 'prevThread', label: 'Previous thread', view: 'Conversation', default: 'ArrowLeft', motion: true },
  { id: 'nextThread', label: 'Next thread', view: 'Conversation', default: 'ArrowRight', motion: true },
  { id: 'prevChange', label: 'Previous change, or the file before', view: 'Files', default: 'p', motion: true },
  { id: 'nextChange', label: 'Next change, or the next file', view: 'Files', default: 'n', motion: true },
  { id: 'toggleViewed', label: 'Mark the file viewed, or not', view: 'Files', default: 'v' },
  { id: 'prevComment', label: 'Previous comment, or the thread before', view: 'Conversation', default: 'p', motion: true },
  { id: 'nextComment', label: 'Next comment, or the next thread', view: 'Conversation', default: 'n', motion: true },
  { id: 'reply', label: 'Write a reply', view: 'Conversation', default: 'r' },
  { id: 'toggleResolved', label: 'Resolve the thread, or unresolve it', view: 'Conversation', default: 'e' },
  { id: 'quickOpen', label: 'Open a pull request', view: 'Anywhere', default: 'Ctrl+K' },
  { id: 'refresh', label: 'Refresh the page', view: 'Anywhere', default: 'Ctrl+R' },
  { id: 'merge', label: 'Merge or close the pull request', view: 'Anywhere', default: 'Ctrl+Shift+M' },
  { id: 'prevStop', label: 'Previous stop', view: 'Guided review', default: 'Alt+[', motion: true },
  { id: 'nextStop', label: 'Next stop', view: 'Guided review', default: 'Alt+]', motion: true },
  { id: 'vimDown', label: 'Next row, or scroll down', view: 'Anywhere', default: 'j', motion: true },
  { id: 'vimUp', label: 'Previous row, or scroll up', view: 'Anywhere', default: 'k', motion: true },
  { id: 'vimLeft', label: 'Left: previous thread, or the tab before', view: 'Anywhere', default: 'h', motion: true },
  { id: 'vimRight', label: 'Right: next thread, or the next tab', view: 'Anywhere', default: 'l', motion: true },
  { id: 'vimFirst', label: 'First row, or the top', view: 'Anywhere', default: 'g g' },
  { id: 'vimLast', label: 'Last row, or the bottom', view: 'Anywhere', default: 'G' },
  { id: 'vimHalfDown', label: 'Scroll half a page down', view: 'Anywhere', default: 'Ctrl+D' },
  { id: 'vimHalfUp', label: 'Scroll half a page up', view: 'Anywhere', default: 'Ctrl+U' },
  { id: 'vimPrevPane', label: 'Previous pane', view: 'Anywhere', default: 'Ctrl+H' },
  { id: 'vimNextPane', label: 'Next pane', view: 'Anywhere', default: 'Ctrl+L' },
  { id: 'vimNextView', label: 'Next review view', view: 'Anywhere', default: 'g t' },
  { id: 'vimPrevView', label: 'Previous review view', view: 'Anywhere', default: 'g T' },
  { id: 'vimSearch', label: 'Open a pull request', view: 'Anywhere', default: '/' },
  { id: 'vimBack', label: 'Back to the pull request list', view: 'Anywhere', default: 'q' },
  { id: 'vimLeave', label: 'Leave a text field', view: 'Anywhere', default: 'Escape' },
] as const

/** How long each next key of a sequence may take; after that the keys before it stand alone. */
export const SEQUENCE_WAIT = 800

export type KeybindingAction = (typeof KEYBINDING_ACTIONS)[number]['id']
export type Keybindings = Record<KeybindingAction, string>

export const DEFAULT_KEYBINDINGS = Object.fromEntries(KEYBINDING_ACTIONS.map((a) => [a.id, a.default])) as Keybindings
const bindings = ref<Keybindings>({ ...DEFAULT_KEYBINDINGS })
let loaded: Promise<void> | null = null

export { keyLabel, keyTitle }

const isHeld = (event: KeyboardEvent): boolean => event.ctrlKey || event.metaKey || event.altKey

/** The key from a keydown as a binding stores it: `j`, `G`, `Shift+ArrowUp`, `Ctrl+P`, `Ctrl+Shift+K`. */
export function strokeOf(event: KeyboardEvent): string {
  const char = event.key.length === 1
  // Shift alone already shows in the character it types.
  if (char && !isHeld(event)) return event.key
  const mods = [event.ctrlKey && 'Ctrl', event.altKey && 'Alt', event.shiftKey && 'Shift', event.metaKey && 'Meta'].filter(Boolean)
  return [...mods, char ? event.key.toUpperCase() : event.key].join('+')
}

/** The key a keydown binds to an action, or why it can't. */
export function keyFor(action: KeybindingAction, event: KeyboardEvent): string | { error: string } {
  if (!isHeld(event)) {
    if (action === 'vimLeave' && event.key !== 'Escape') return { error: 'Use Escape, or hold Ctrl, Alt or Meta with the key.' }
    if (event.key === ' ' || event.key === 'Enter') return { error: 'Space and Enter press buttons, so they can’t be used here.' }
  }
  return strokeOf(event)
}

async function save(next: Keybindings): Promise<string | null> {
  try {
    await SetKeybindings(next)
    bindings.value = next
    return null
  } catch (e: unknown) {
    return errorMessage(e)
  }
}

const REVIEW_VIEWS = ['Files', 'Conversation']

/** Files and Conversation never show together, so only they may share keys: a guided review has either one open inside it. */
function rivalsOf(action: KeybindingAction) {
  const view = KEYBINDING_ACTIONS.find((a) => a.id === action)?.view ?? ''
  return KEYBINDING_ACTIONS.filter((a) => a.id !== action && (a.view === view || !REVIEW_VIEWS.includes(view) || !REVIEW_VIEWS.includes(a.view)))
}

/** The shorter of two such bindings would run before the longer could be typed. */
const overlaps = (a: string, b: string): boolean => a.startsWith(`${b} `) || b.startsWith(`${a} `)

/**
 * Binds `key` to an action, or unbinds it when `key` is empty. Resolves to an error message instead when an
 * action that can be active at the same time has it or overlaps it.
 */
export async function setBinding(action: KeybindingAction, key: string): Promise<string | null> {
  if (!key) return save({ ...bindings.value, [action]: '' })
  const others = rivalsOf(action)
  const clash = others.find((a) => bindings.value[a.id] === key)
  if (clash) return `${keyLabel(key)} is already used for ${clash.label}.`
  const overlap = others.find((a) => bindings.value[a.id] && overlaps(bindings.value[a.id], key))
  if (overlap) return `${keyLabel(key)} overlaps ${keyLabel(bindings.value[overlap.id])}, used for ${overlap.label}.`
  return save({ ...bindings.value, [action]: key })
}

/** Shortcut keys from settings.toml, falling back to defaults until loaded or when loading fails. */
export function useKeybindings() {
  loaded ??= GetKeybindings()
    .then((saved) => {
      const known = new Map(Object.entries(saved ?? {}).filter(([id]) => id in DEFAULT_KEYBINDINGS))
      const next: Keybindings = { ...DEFAULT_KEYBINDINGS, ...Object.fromEntries(known) }
      // An action added since the save starts unbound when its default would take over a saved key.
      for (const { id } of KEYBINDING_ACTIONS) {
        const taken = rivalsOf(id).some((a) => {
          const key = known.get(a.id)
          return !!key && (key === next[id] || overlaps(key, next[id]))
        })
        if (!known.has(id) && taken) next[id] = ''
      }
      bindings.value = next
    })
    .catch(() => {})
  return {
    bindings,
    reset: () => save({ ...DEFAULT_KEYBINDINGS }),
  }
}
