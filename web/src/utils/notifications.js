/**
 * Browser Notification, Web Push (VAPID), & Screen WakeLock utility for live stage alerts.
 */

export const STAGE_ALERTS_KEY = 'micup_stage_alerts_enabled'
export const IOS_INSTALL_HINT_DISMISSED_KEY = 'micup_ios_install_hint_dismissed'

let wakeLockInstance = null
let wakeLockInFlight = null
let wakeLockDesired = false
let wakeLockVisibilityBound = false
let swRegistrationPromise = null
let vapidKeyPromise = null

function handleWakeLockVisibility() {
    if (typeof document === 'undefined') return
    if (document.visibilityState === 'visible' && wakeLockDesired && !wakeLockInstance) {
        void acquireWakeLockNow()
    }
}

async function acquireWakeLockNow() {
    if (typeof navigator === 'undefined' || !('wakeLock' in navigator)) return null
    if (wakeLockInstance) return wakeLockInstance
    if (wakeLockInFlight) return wakeLockInFlight

    wakeLockInFlight = (async () => {
        try {
            const sentinel = await navigator.wakeLock.request('screen')
            if (!wakeLockDesired) {
                try {
                    await sentinel.release?.()
                } catch {}
                return null
            }
            wakeLockInstance = sentinel
            sentinel.addEventListener?.('release', () => {
                if (wakeLockInstance === sentinel) {
                    wakeLockInstance = null
                }
            })
            return sentinel
        } catch {
            return null
        } finally {
            wakeLockInFlight = null
        }
    })()
    return wakeLockInFlight
}

/**
 * Registers the Service Worker for mobile notifications and Web Push.
 */
export async function registerServiceWorker() {
    if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) {
        return null
    }
    if (!swRegistrationPromise) {
        swRegistrationPromise = navigator.serviceWorker
            .register('/sw.js')
            .then(reg => reg)
            .catch(err => {
                console.warn('Service worker registration failed:', err)
                swRegistrationPromise = null
                return null
            })
    }
    return swRegistrationPromise
}

export function isNotificationGranted() {
    return typeof window !== 'undefined' && 'Notification' in window && Notification.permission === 'granted'
}

export function areStageAlertsEnabled() {
    if (!isNotificationGranted()) return false
    try {
        const pref = localStorage.getItem(STAGE_ALERTS_KEY)
        return pref !== 'false'
    } catch {
        return true
    }
}

export function setStageAlertsEnabled(enabled) {
    if (typeof window === 'undefined') return
    try {
        localStorage.setItem(STAGE_ALERTS_KEY, enabled ? 'true' : 'false')
    } catch {}
}

export async function requestNotificationPermission() {
    if (typeof window === 'undefined' || !('Notification' in window)) {
        return 'unsupported'
    }
    if (Notification.permission === 'granted') {
        setStageAlertsEnabled(true)
        if ('serviceWorker' in navigator) {
            registerServiceWorker().catch(() => {})
        }
        return 'granted'
    }
    try {
        const res = await Notification.requestPermission()
        if (res === 'granted') {
            setStageAlertsEnabled(true)
            if ('serviceWorker' in navigator) {
                registerServiceWorker().catch(() => {})
            }
        }
        return res
    } catch {
        return Notification.permission
    }
}

export async function sendSingerNotification(title, options = {}) {
    if (typeof window === 'undefined' || !('Notification' in window)) return null
    if (!areStageAlertsEnabled()) return null

    const notificationOptions = {
        icon: '/icon-192.png',
        badge: '/icon-192.png',
        vibrate: [300, 100, 300, 100, 500],
        requireInteraction: true,
        ...options,
    }

    if (typeof navigator !== 'undefined' && 'serviceWorker' in navigator) {
        try {
            const reg = await navigator.serviceWorker.ready
            if (reg && typeof reg.showNotification === 'function') {
                await reg.showNotification(title, notificationOptions)
                return true
            }
        } catch {}
    }

    try {
        const notif = new Notification(title, notificationOptions)
        notif.onclick = () => {
            window.focus()
            notif.close()
        }
        return notif
    } catch {
        return null
    }
}

/**
 * Requests a Screen Wake Lock and re-acquires it on visibilitychange while
 * active, because browsers release wake locks whenever a tab is hidden.
 */
export async function requestScreenWakeLock() {
    wakeLockDesired = true
    if (!wakeLockVisibilityBound && typeof document !== 'undefined' && document.addEventListener) {
        document.addEventListener('visibilitychange', handleWakeLockVisibility)
        wakeLockVisibilityBound = true
    }
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return null
    }
    return acquireWakeLockNow()
}

export function releaseScreenWakeLock() {
    wakeLockDesired = false
    if (wakeLockVisibilityBound && typeof document !== 'undefined' && document.removeEventListener) {
        document.removeEventListener('visibilitychange', handleWakeLockVisibility)
        wakeLockVisibilityBound = false
    }
    try {
        if (wakeLockInstance) {
            wakeLockInstance.release()
            wakeLockInstance = null
        }
    } catch {}
}

export function urlBase64ToUint8Array(base64String) {
    const padding = '='.repeat((4 - (base64String.length % 4)) % 4)
    const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/')
    const raw = atob(base64)
    const out = new Uint8Array(raw.length)
    for (let i = 0; i < raw.length; i++) {
        out[i] = raw.charCodeAt(i)
    }
    return out
}

export async function fetchVapidPublicKey(apiClient) {
    if (!apiClient || typeof apiClient.get !== 'function') return ''
    if (!vapidKeyPromise) {
        vapidKeyPromise = apiClient
            .get('/push/vapid-public-key')
            .then((res) => (res?.enabled && res?.public_key ? res.public_key : ''))
            .catch(() => {
                vapidKeyPromise = null
                return ''
            })
    }
    return vapidKeyPromise
}

export function serializePushSubscription(sub) {
    if (!sub || typeof sub.toJSON !== 'function') return null
    const json = sub.toJSON()
    if (!json?.endpoint || !json?.keys?.p256dh || !json?.keys?.auth) return null
    return {
        endpoint: json.endpoint,
        keys: {
            p256dh: json.keys.p256dh,
            auth: json.keys.auth,
        },
    }
}

export async function ensurePushSubscription(apiClient) {
    if (typeof window === 'undefined' || !('PushManager' in window)) return null
    if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return null
    if (!areStageAlertsEnabled()) return null

    const registered = await registerServiceWorker()
    if (!registered) return null
    const reg = await navigator.serviceWorker.ready
    if (!reg?.pushManager) return null

    let existing = await reg.pushManager.getSubscription()
    if (!existing) {
        const publicKey = await fetchVapidPublicKey(apiClient)
        if (!publicKey) return null
        try {
            existing = await reg.pushManager.subscribe({
                userVisibleOnly: true,
                applicationServerKey: urlBase64ToUint8Array(publicKey),
            })
        } catch {
            return null
        }
    }
    return serializePushSubscription(existing)
}

function isPushEligibleRequest(req) {
    if (!req?.id || !req?.cancel_token) return false
    return req.status === 'pending' || req.status === 'accepted' || req.status === 'up_next'
}

export async function syncRequestPushSubscriptions(eventId, requests, apiClient, subOverride = null) {
    if (!eventId || !Array.isArray(requests) || requests.length === 0 || !apiClient?.put) return 0
    const eligible = requests.filter(isPushEligibleRequest)
    if (eligible.length === 0) return 0

    const sub = subOverride || (await ensurePushSubscription(apiClient))
    if (!sub) return 0

    let synced = 0
    for (const req of eligible) {
        try {
            await apiClient.put(
                `/events/${encodeURIComponent(eventId)}/requests/${encodeURIComponent(req.id)}/push-subscription`,
                sub,
                { 'X-Cancel-Token': req.cancel_token },
            )
            synced++
        } catch {
            // Best-effort; in-page polling remains active when foregrounded.
        }
    }
    return synced
}

export async function clearRequestPushSubscriptions(eventId, requests, apiClient) {
    if (!eventId || !Array.isArray(requests) || requests.length === 0 || !apiClient?.delete) return
    const eligible = requests.filter(isPushEligibleRequest)
    for (const req of eligible) {
        try {
            await apiClient.delete(
                `/events/${encodeURIComponent(eventId)}/requests/${encodeURIComponent(req.id)}/push-subscription`,
                null,
                { 'X-Cancel-Token': req.cancel_token },
            )
        } catch {}
    }
}

/**
 * Returns true on iOS Safari tabs (not installed to Home Screen), where Apple
 * requires standalone PWA mode for lock-screen Web Push alerts.
 */
export function shouldShowIosInstallHint(win = typeof window !== 'undefined' ? window : null, nav = typeof navigator !== 'undefined' ? navigator : null) {
    if (!win || !nav) return false
    const ua = nav.userAgent || ''
    const isIos = /iPhone|iPad|iPod/i.test(ua) || (nav.platform === 'MacIntel' && nav.maxTouchPoints > 1)
    if (!isIos) return false
    const isStandalone = Boolean(nav.standalone) || Boolean(win.matchMedia?.('(display-mode: standalone)')?.matches)
    return !isStandalone
}

export function resetNotificationsStateForTests() {
    releaseScreenWakeLock()
    wakeLockInFlight = null
    swRegistrationPromise = null
    vapidKeyPromise = null
}
