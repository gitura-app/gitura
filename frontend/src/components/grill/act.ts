import { ref } from 'vue'
import { toast } from 'vue-sonner'
import { errorMessage } from '@/lib/utils'

/** Runs a grill binding, telling the user what failed; resolves to whether it worked. */
export async function act(run: () => Promise<unknown>, what: string): Promise<boolean> {
  try {
    await run()
    return true
  } catch (err) {
    toast.error(`Could not ${what}: ${errorMessage(err)}`)
    return false
  }
}

/** Runs run for Ctrl+Enter (⌘ on a Mac) in a note box, where Enter alone starts a new line; not while an input method is composing. */
export function onCtrlEnter(e: KeyboardEvent, run: () => unknown): void {
  if (e.isComposing || e.key !== 'Enter' || !(e.ctrlKey || e.metaKey)) return
  e.preventDefault()
  void run()
}

/** Wraps a button's action with a flag that is true while it runs, for BusyLabel; a press while it runs is dropped. */
export function pending<A extends unknown[]>(run: (...args: A) => Promise<unknown>) {
  const busy = ref(false)
  async function start(...args: A): Promise<void> {
    if (busy.value) return
    busy.value = true
    try {
      await run(...args)
    } finally {
      busy.value = false
    }
  }
  return { busy, start }
}
