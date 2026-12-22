import { useAuth } from '@/composables/useAuth'
import { serverBuild } from '@/lib/platform/serverBuild'
import { parsePR } from '@/lib/pr/prParam'
import type { PRRef } from '@/types/pr'

interface Notice {
  kind: string
  id?: string
}

function isNotice(data: unknown): data is Notice & { type: 'notice' } {
  return typeof data === 'object' && data !== null && 'type' in data && data.type === 'notice' && 'kind' in data && typeof data.kind === 'string'
}

function isPing(data: unknown): boolean {
  return typeof data === 'object' && data !== null && 'type' in data && data.type === 'ping'
}

/**
 * Opens what a push notification names, in the server build: the service worker messages an open tab, or opens a new
 * one on `?notice=kind:id`, which the shell hands to `openNoticeParam` once it is signed in.
 */
export function useNotices(open: { inbox: () => void; guide: (id: string) => void; grill: (id: string) => void; proposals: (pr: PRRef) => void }) {
  const { authState } = useAuth()

  /** Opens what a notification names; a finished run has nothing to open. */
  function openNotice({ kind, id }: Notice) {
    if (kind === 'inbox') open.inbox()
    else if (kind === 'review' && id) open.guide(id)
    else if (kind === 'grill' && id) open.grill(id)
    else if (kind === 'proposal' && id) {
      const pr = parsePR(id)
      if (pr) open.proposals(pr)
    }
  }

  function openNoticeParam() {
    const url = new URL(location.href)
    const notice = url.searchParams.get('notice')
    if (notice === null) return
    url.searchParams.delete('notice')
    history.replaceState(history.state, '', url)
    const at = notice.indexOf(':')
    openNotice(at < 0 ? { kind: notice } : { kind: notice.slice(0, at), id: notice.slice(at + 1) })
  }

  // The service worker pings before showing or opening a notice, to skip tabs that can't open one.
  if (serverBuild()) navigator.serviceWorker?.addEventListener('message', (e: MessageEvent<unknown>) => {
    if (isPing(e.data) && authState.value.is_authenticated) e.ports[0]?.postMessage('ready')
    else if (isNotice(e.data)) openNotice(e.data)
  })

  return { openNoticeParam }
}
