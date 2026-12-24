import { describe, it, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import {
    requestScreenWakeLock,
    releaseScreenWakeLock,
    syncRequestPushSubscriptions,
    clearRequestPushSubscriptions,
    shouldShowIosInstallHint,
    resetNotificationsStateForTests,
} from './notifications.js'

describe('notifications wake lock & Web Push helpers', () => {
    beforeEach(() => {
        resetNotificationsStateForTests()
    })

    it('re-acquires Screen Wake Lock on visibilitychange until released', async () => {
        const listeners = new Map()
        let visibilityState = 'visible'
        let requestCount = 0
        let releaseCount = 0

        const prevDocDesc = Object.getOwnPropertyDescriptor(globalThis, 'document')
        const prevNavDesc = Object.getOwnPropertyDescriptor(globalThis, 'navigator')

        Object.defineProperty(globalThis, 'document', {
            configurable: true,
            value: {
                get visibilityState() { return visibilityState },
                addEventListener(type, fn) { listeners.set(type, fn) },
                removeEventListener(type, fn) { if (listeners.get(type) === fn) listeners.delete(type) },
            },
        })

        const sentinels = []
        Object.defineProperty(globalThis, 'navigator', {
            configurable: true,
            value: {
                wakeLock: {
                    async request(kind) {
                        assert.equal(kind, 'screen')
                        requestCount++
                        let releaseCb = null
                        const sentinel = {
                            addEventListener(evt, cb) { if (evt === 'release') releaseCb = cb },
                            release() { releaseCount++; releaseCb?.() },
                            simulateBrowserRelease() { releaseCb?.() },
                        }
                        sentinels.push(sentinel)
                        return sentinel
                    },
                },
            },
        })

        try {
            await requestScreenWakeLock()
            assert.equal(requestCount, 1)

            // Browser releases wake lock when tab goes hidden
            visibilityState = 'hidden'
            sentinels[0].simulateBrowserRelease()
            listeners.get('visibilitychange')?.()
            assert.equal(requestCount, 1)

            // Returning to foreground re-acquires automatically
            visibilityState = 'visible'
            listeners.get('visibilitychange')?.()
            await new Promise((r) => setTimeout(r, 0))
            assert.equal(requestCount, 2)

            // Explicit release stops future re-acquisition
            releaseScreenWakeLock()
            assert.equal(releaseCount, 1)
            assert.equal(listeners.has('visibilitychange'), false)
        } finally {
            if (prevDocDesc) Object.defineProperty(globalThis, 'document', prevDocDesc)
            else delete globalThis.document
            if (prevNavDesc) Object.defineProperty(globalThis, 'navigator', prevNavDesc)
        }
    })

    it('releases an in-flight Wake Lock sentinel if released before request resolves', async () => {
        let resolveReq = null
        let released = false
        const prevDocDesc = Object.getOwnPropertyDescriptor(globalThis, 'document')
        const prevNavDesc = Object.getOwnPropertyDescriptor(globalThis, 'navigator')

        Object.defineProperty(globalThis, 'document', {
            configurable: true,
            value: { visibilityState: 'visible', addEventListener() {}, removeEventListener() {} },
        })
        Object.defineProperty(globalThis, 'navigator', {
            configurable: true,
            value: {
                wakeLock: {
                    request() {
                        return new Promise((resolve) => { resolveReq = resolve })
                    },
                },
            },
        })

        try {
            const pending = requestScreenWakeLock()
            releaseScreenWakeLock()
            resolveReq({ release() { released = true } })
            const result = await pending
            assert.equal(result, null)
            assert.equal(released, true)
        } finally {
            if (prevDocDesc) Object.defineProperty(globalThis, 'document', prevDocDesc)
            else delete globalThis.document
            if (prevNavDesc) Object.defineProperty(globalThis, 'navigator', prevNavDesc)
        }
    })

    it('syncs and clears Web Push subscriptions only for eligible active requests', async () => {
        const calls = []
        const fakeApi = {
            async put(path, body, headers) {
                calls.push({ method: 'PUT', path, body, headers })
            },
            async delete(path, body, headers) {
                calls.push({ method: 'DELETE', path, body, headers })
            },
        }
        const sub = {
            endpoint: 'https://fcm.googleapis.com/fcm/send/abc',
            keys: { p256dh: 'pub', auth: 'sec' },
        }
        const reqs = [
            { id: 'req-1', status: 'accepted', cancel_token: 'tok-1' },
            { id: 'req-2', status: 'completed', cancel_token: 'tok-2' },
            { id: 'req-3', status: 'pending', cancel_token: '' },
        ]

        const count = await syncRequestPushSubscriptions('evt-1', reqs, fakeApi, sub)
        assert.equal(count, 1)
        assert.equal(calls.length, 1)
        assert.equal(calls[0].method, 'PUT')
        assert.equal(calls[0].path, '/events/evt-1/requests/req-1/push-subscription')
        assert.deepEqual(calls[0].headers, { 'X-Cancel-Token': 'tok-1' })
        assert.deepEqual(calls[0].body, sub)

        await clearRequestPushSubscriptions('evt-1', reqs, fakeApi)
        assert.equal(calls.length, 2)
        assert.equal(calls[1].method, 'DELETE')
        assert.equal(calls[1].path, '/events/evt-1/requests/req-1/push-subscription')
        assert.deepEqual(calls[1].headers, { 'X-Cancel-Token': 'tok-1' })
    })

    it('shows iOS Add-to-Home-Screen hint only in non-standalone iOS Safari', () => {
        const matchStandalone = (matches) => ({
            matchMedia: () => ({ matches }),
        })
        assert.equal(
            shouldShowIosInstallHint(matchStandalone(false), { userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)', standalone: false }),
            true,
        )
        assert.equal(
            shouldShowIosInstallHint(matchStandalone(true), { userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)', standalone: false }),
            false,
        )
        assert.equal(
            shouldShowIosInstallHint(matchStandalone(false), { userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)', standalone: true }),
            false,
        )
        assert.equal(
            shouldShowIosInstallHint(matchStandalone(false), { userAgent: 'Mozilla/5.0 (Linux; Android 14; Pixel 8) Chrome/125.0', standalone: false }),
            false,
        )
    })
})
