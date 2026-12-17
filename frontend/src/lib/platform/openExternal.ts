import { wails } from './desktop'
import { serverBuild } from './serverBuild'

/** Opens url in the viewer's browser; on desktop that is the system browser. */
export function openExternal(url: string): void {
  if (serverBuild()) window.open(url, '_blank', 'noopener,noreferrer')
  else void wails().then(({ Browser }) => Browser.OpenURL(url))
}

/** Copies text to the viewer's clipboard; a server build's tab has no Wails runtime. */
export function copyText(text: string): Promise<void> {
  return serverBuild() ? navigator.clipboard.writeText(text) : wails().then(({ Clipboard }) => Clipboard.SetText(text))
}
