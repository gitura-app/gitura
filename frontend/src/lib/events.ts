import { Events } from '@wailsio/runtime'
import { UI_PREFIX } from '@/lib/http'
import { serverBuild } from '@/lib/serverMode'

/** The server build's one event stream, opened on the first subscription. */
let stream: EventSource | undefined

function eventStream(): EventSource {
  stream ??= new EventSource(UI_PREFIX + '/events')
  return stream
}

/**
 * Calls fn with each payload of the backend event name until the returned function is called. The server build
 * delivers events over its event stream; the desktop window, and the hub, as Wails events.
 */
export function onEvent<T = unknown>(name: string, fn: (data: T) => void): () => void {
  if (!serverBuild()) {
    return Events.On(name, (e: { data: T }) => fn(e.data))
  }
  const listener = (e: MessageEvent<string>) => fn(JSON.parse(e.data) as T)
  const source = eventStream()
  source.addEventListener(name, listener)
  return () => source.removeEventListener(name, listener)
}
