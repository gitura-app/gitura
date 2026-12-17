import { UI_PREFIX } from '@/lib/platform/http'
import { serverBuild } from '@/lib/platform/serverBuild'
import { wails } from '@/lib/platform/desktop'

/** The server build's one event stream, opened on the first subscription. */
let stream: EventSource | undefined

function eventStream(): EventSource {
  stream ??= new EventSource(UI_PREFIX + '/events')
  return stream
}

/**
 * Calls fn with each payload of the backend event name until the returned function is called. The server build
 * delivers events over its event stream; the desktop window as Wails events, whose runtime main.ts loads before
 * mount, so the subscription starts a microtask later.
 */
export function onEvent<T = unknown>(name: string, fn: (data: T) => void): () => void {
  if (!serverBuild()) {
    let off: (() => void) | undefined
    let stopped = false
    void wails().then(({ Events }) => {
      if (!stopped) off = Events.On(name, (e: { data: T }) => fn(e.data))
    })
    return () => {
      stopped = true
      off?.()
    }
  }
  const listener = (e: MessageEvent<string>) => fn(JSON.parse(e.data) as T)
  const source = eventStream()
  source.addEventListener(name, listener)
  return () => source.removeEventListener(name, listener)
}
