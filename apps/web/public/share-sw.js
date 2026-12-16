// Android share sheet → Kantong (manifest share_target). The POST carries no auth
// cookie (SameSite=Strict), so stash the photo here and let the open app upload it.
self.addEventListener('fetch', (e) => {
  if (e.request.method !== 'POST' || new URL(e.request.url).pathname !== '/share') return
  e.respondWith((async () => {
    const file = (await e.request.formData()).get('image')
    if (file) await (await caches.open('share')).put('/shared-receipt', new Response(file))
    return Response.redirect('/?receipt', 303)
  })())
})

// Web Push (Akun & perangkat → Notifikasi aplikasi): e.g. "Transaksi tercatat" once Hermes has recorded a shared receipt.
self.addEventListener('push', (e) => {
  const d = e.data?.json() ?? {}
  e.waitUntil(self.registration.showNotification(d.title || 'Kantong', { body: d.body, icon: '/icon-192.png', badge: '/favicon.png' }))
})
self.addEventListener('notificationclick', (e) => {
  e.notification.close()
  e.waitUntil((async () => {
    const [win] = await clients.matchAll({ type: 'window', includeUncontrolled: true })
    return win ? win.focus() : clients.openWindow('/#/tx')
  })())
})
