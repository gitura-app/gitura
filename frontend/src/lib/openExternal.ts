import { Browser, Clipboard } from '@wailsio/runtime'
import { serverMode } from './serverMode'

/** Opens url in the viewer's browser; on desktop that is the system browser. */
export function openExternal(url: string): void {
  if (serverMode()) window.open(url, '_blank', 'noopener,noreferrer')
  else void Browser.OpenURL(url)
}

/** Copies text to the viewer's clipboard; a server build's runtime clipboard is a no-op. */
export function copyText(text: string): Promise<void> {
  return serverMode() ? navigator.clipboard.writeText(text) : Clipboard.SetText(text)
}
