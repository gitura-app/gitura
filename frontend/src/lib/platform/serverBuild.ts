import { setEmbedded } from '@/lib/platform/embedded'
import { UI_PREFIX } from '@/lib/platform/http'

let server = false

/** Whether the backend serving the page is the server build. */
interface Build {
  server: boolean
  embedded?: boolean
}

/** Asks once, before the app mounts, whether the server build serves the page; a failed call counts as desktop. */
export async function loadBuild(): Promise<void> {
  try {
    const res = await fetch(UI_PREFIX + '/build', { headers: { Accept: 'application/json' } })
    const build: Build = res.ok ? ((await res.json()) as Build) : { server: false }
    server = build.server
    setEmbedded(build.embedded === true)
  } catch {
    server = false
  }
}

/**
 * Whether the server build serves the page: a browser tab with no Wails runtime, so nothing may call a binding
 * or the runtime. Synchronous so a click handler keeps its user gesture.
 */
export function serverBuild(): boolean {
  return server
}
