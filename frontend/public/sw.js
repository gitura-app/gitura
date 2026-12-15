// Web push for the server build. A push carries {kind, title, body?, id?}.

self.addEventListener('push', (event) => {
  const notice = event.data ? event.data.json() : null
  if (!notice || !notice.title) return
  event.waitUntil(
    (async () => {
      // The user is looking at gitura, which already shows the change. Browsers allow a silent push only then.
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
      if (windows.some((w) => w.visibilityState === 'visible')) return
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
      const [win] = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
      if (win) {
        await win.focus()
        win.postMessage({ type: 'notice', kind, id })
        return
      }
      await self.clients.openWindow('/?notice=' + encodeURIComponent(kind + ':' + (id || '')))
    })(),
  )
})
