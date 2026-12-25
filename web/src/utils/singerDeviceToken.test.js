import test from 'node:test'
import assert from 'node:assert/strict'
import {
    buildSingerDeviceHeaders,
    getSingerDeviceToken,
    setSingerDeviceToken,
} from './singerDeviceToken.js'

test('singer device token helpers round-trip and build flat X-Singer-Device header map', () => {
    const store = new Map()
    const prevLocalStorage = globalThis.localStorage
    globalThis.localStorage = {
        getItem: (k) => (store.has(k) ? store.get(k) : null),
        setItem: (k, v) => store.set(k, String(v)),
        removeItem: (k) => store.delete(k),
    }
    try {
        assert.equal(getSingerDeviceToken(), '')
        assert.equal(buildSingerDeviceHeaders(), undefined)

        setSingerDeviceToken('signed-device-token.abc')
        assert.equal(getSingerDeviceToken(), 'signed-device-token.abc')
        assert.deepEqual(buildSingerDeviceHeaders(), {
            'X-Singer-Device': 'signed-device-token.abc',
        })
    } finally {
        globalThis.localStorage = prevLocalStorage
    }
})
