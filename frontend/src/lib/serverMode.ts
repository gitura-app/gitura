import { ServerMode } from '@/bindings/app/internal/app/app'
import { UI_PREFIX } from '@/lib/http'

let server = false
let laravelServer = false

/** Whether the backend serving the page is the server build. */
interface Build {
  server: boolean
}

/**
 * Asks once, before the app mounts, which build serves the page: the server build, the hub (a Wails server
 * build) or the desktop window. A failed call counts as desktop.
 */
export async function loadServerMode(): Promise<void> {
  try {
    const res = await fetch(UI_PREFIX + '/build', { headers: { Accept: 'application/json' } })
    laravelServer = res.ok && ((await res.json()) as Build).server
  } catch {
    laravelServer = false
  }
  if (laravelServer) {
    server = true
    return
  }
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

/** Whether the server build serves the page: a browser tab with no Wails runtime. */
export function serverBuild(): boolean {
  return laravelServer
}
