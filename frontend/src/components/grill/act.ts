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
