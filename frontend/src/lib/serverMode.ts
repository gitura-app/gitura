import { ServerMode } from '@/bindings/gitura/internal/app/app'

let server = false

/** Asks once whether this is a server build, before the app mounts; a failed call counts as desktop. */
export async function loadServerMode(): Promise<void> {
  try {
    server = await ServerMode()
  } catch {
    server = false
  }
}

/** Whether the UI runs in a browser tab served by a server build. Synchronous so a click handler keeps its user gesture. */
export function serverMode(): boolean {
  return server
}
