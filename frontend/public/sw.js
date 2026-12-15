// Web push for the server build. A push carries {kind, title, body?, id?}.

// Same-origin windows include tabs that don't run the app (the guest landing page), so only a window that
// answers a ping can show or open a notice.
function ping(win) {
  return new Promise((resolve) => {
    const channel = new MessageChannel()
    const timer = setTimeout(() => resolve(false), 300)
    channel.port1.onmessage = () => {
      clearTimeout(timer)
      resolve(true)
    }
    win.postMessage({ type: 'ping' }, [channel.port2])
  })
}

async function findWindows() {
  const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
  const ready = await Promise.all(windows.map(ping))
  return { windows, apps: windows.filter((_, i) => ready[i]) }
}

self.addEventListener('push', (event) => {
  const notice = event.data ? event.data.json() : null
  if (!notice || !notice.title) return
  event.waitUntil(
    (async () => {
      // The user is looking at gitura, which already shows the change. Browsers allow a silent push only then.
      const { apps } = await findWindows()
      if (apps.some((w) => w.visibilityState === 'visible')) return
      await self.registration.showNotification(notice.title, {
        body: notice.body,
        tag: notice.kind + ':' + (notice.id || ''),
        icon: '/icon.png',
        data: { kind: notice.kind, id: notice.id },
      })
    })(),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const { kind, id } = event.notification.data || {}
  event.waitUntil(
    (async () => {
      const { apps } = await findWindows()
      const app = apps.find((w) => w.visibilityState === 'visible') || apps[0]
      if (app) {
        await app.focus()
        app.postMessage({ type: 'notice', kind, id })
        return
      }
      // A tab that didn't answer may still be the app, slow to reply; navigating it would discard its drafts.
      await self.clients.openWindow('/?notice=' + encodeURIComponent(kind + ':' + (id || '')))
    })(),
  )
})
