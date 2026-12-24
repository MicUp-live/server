/**
 * MicUp Service Worker for mobile Web Notifications & Web Push stage alerts.
 */

self.addEventListener('install', () => {
    self.skipWaiting()
})

self.addEventListener('activate', (event) => {
    event.waitUntil(self.clients.claim())
})

self.addEventListener('push', (event) => {
    let payload = {}
    if (event.data) {
        try {
            payload = event.data.json()
        } catch {
            payload = { body: event.data.text() }
        }
    }
    const title = payload.title || 'MicUp Stage Alert'
    const options = {
        body: payload.body || 'Check the live karaoke queue.',
        tag: payload.tag || 'micup-stage-alert',
        icon: '/icon-192.png',
        badge: '/icon-192.png',
        vibrate: [300, 100, 300, 100, 500],
        requireInteraction: true,
        data: {
            url: payload.url || '/',
        },
    }
    event.waitUntil(self.registration.showNotification(title, options))
})

self.addEventListener('notificationclick', (event) => {
    event.notification.close()
    const rawUrl = event.notification.data?.url
    const targetUrl = typeof rawUrl === 'string' && rawUrl.startsWith('/') ? rawUrl : '/'
    event.waitUntil(
        self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clientList) => {
            const targetPath = new URL(targetUrl, self.location.origin).href
            for (const client of clientList) {
                if (client.url === targetPath && 'focus' in client) {
                    return client.focus()
                }
            }
            for (const client of clientList) {
                if ('focus' in client) {
                    if ('navigate' in client) {
                        return client.navigate(targetPath).then((navigated) => (navigated || client).focus()).catch(() => client.focus())
                    }
                    return client.focus()
                }
            }
            if (self.clients.openWindow) {
                return self.clients.openWindow(targetUrl)
            }
            return null
        })
    )
})
