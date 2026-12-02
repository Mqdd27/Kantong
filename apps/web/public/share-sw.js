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
