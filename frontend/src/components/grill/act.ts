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

/** Runs run for Enter in a note box, except while an input method is still composing the text. */
export function onEnter(e: KeyboardEvent, run: () => unknown): void {
  if (e.isComposing) return
  e.preventDefault()
  void run()
}
