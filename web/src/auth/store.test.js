import test from 'node:test'
import assert from 'node:assert/strict'
import { setTokens, clearTokens, ApiError } from '../api/client.js'
import {
    user,
    loginWithPasskey,
    passwordLogin,
    register,
    registerPasskey,
    saveAccountChanges,
    changesCredentials,
    isReauthRequired,
} from './store.js'

const storage = new Map()
globalThis.localStorage = {
    getItem: (k) => (storage.has(k) ? storage.get(k) : null),
    setItem: (k, v) => storage.set(k, String(v)),
    removeItem: (k) => storage.delete(k),
}
globalThis.window = globalThis
globalThis.PublicKeyCredential = function PublicKeyCredential() {}
globalThis.dispatchEvent ??= () => true

const bytes = (s) => new TextEncoder().encode(s).buffer
const fakeAssertion = {
    id: 'cred-1',
    rawId: bytes('cred-1'),
    type: 'public-key',
    response: { clientDataJSON: bytes('{}'), authenticatorData: bytes('ad'), signature: bytes('sig'), userHandle: bytes('u1') },
}
const fakeCredential = {
    id: 'cred-2',
    rawId: bytes('cred-2'),
    type: 'public-key',
    response: { clientDataJSON: bytes('{}'), attestationObject: bytes('att'), getTransports: () => ['internal'] },
}
Object.defineProperty(globalThis.navigator, 'credentials', {
    configurable: true,
    writable: true,
    value: { get: async () => fakeAssertion, create: async () => fakeCredential },
})

function jsonResponse(status, body) {
    return {
        ok: status >= 200 && status < 300,
        status,
        headers: { get: () => null },
        json: async () => body,
        text: async () => (body === undefined ? '' : JSON.stringify(body)),
    }
}

/** Install a fetch mock answering by "METHOD /path" (query stripped); records every call. */
function mockFetch(t, routes) {
    const calls = []
    const original = globalThis.fetch
    globalThis.fetch = async (url, opts = {}) => {
        const path = String(url).replace(/^\/api\/v1/, '')
        const key = `${opts.method || 'GET'} ${path.split('?')[0]}`
        calls.push({ key, url: String(url), headers: { ...opts.headers }, body: opts.body ? JSON.parse(opts.body) : undefined })
        const route = routes[key]
        if (!route) return jsonResponse(200, {})
        const [status, body] = typeof route === 'function' ? route() : route
        return jsonResponse(status, body)
    }
    t.after(() => {
        globalThis.fetch = original
        clearTokens()
        user.value = null
        storage.clear()
    })
    return calls
}

const find = (calls, key) => calls.find((c) => c.key === key)
const assertionOptions = { options: { publicKey: { challenge: 'AAAA' } }, session_id: 'sess-login' }

test('passkey login sends the ceremony ID in X-Session-ID, not the URL', async (t) => {
    const calls = mockFetch(t, {
        'POST /auth/passkey/login-options': [200, assertionOptions],
        'POST /auth/passkey/login-verify': [200, { access_token: 'tok-1', user: { id: 'u1' } }],
    })
    await loginWithPasskey('a@example.com')
    const verify = find(calls, 'POST /auth/passkey/login-verify')
    assert.equal(verify.url, '/api/v1/auth/passkey/login-verify')
    assert.equal(verify.headers['X-Session-ID'], 'sess-login')
    assert.equal(user.value.id, 'u1')
})

test('adding a passkey while signed in keeps the current session', async (t) => {
    const signedIn = { id: 'u1', email: 'a@example.com', display_name: 'A' }
    user.value = signedIn
    setTokens('stale-token')
    const calls = mockFetch(t, {
        'POST /auth/refresh': [200, { access_token: 'fresh-token' }],
        'POST /auth/passkey/register-options': [200, { options: { publicKey: { challenge: 'AAAA', user: { id: 'dTE' } } }, session_id: 'sess-reg' }],
        'POST /auth/passkey/register-verify': [200, { registered: true, passkey: { id: 'pk-1', friendly_name: 'Laptop' } }],
    })
    const result = await registerPasskey({ friendlyName: 'Laptop' })
    assert.deepEqual(result, { id: 'pk-1', friendly_name: 'Laptop' })
    assert.equal(user.value, signedIn, 'the signed-in profile is untouched')

    const options = find(calls, 'POST /auth/passkey/register-options')
    const verify = find(calls, 'POST /auth/passkey/register-verify')
    assert.ok(calls.indexOf(find(calls, 'POST /auth/refresh')) < calls.indexOf(options), 'token refreshed before the ceremony')
    assert.equal(options.headers.Authorization, 'Bearer fresh-token')
    assert.equal(verify.headers.Authorization, 'Bearer fresh-token')
    assert.equal(verify.headers['X-Session-ID'], 'sess-reg')
    assert.ok(!verify.url.includes('session_id'), verify.url)
    assert.ok(verify.url.includes('friendly_name=Laptop'))
})

test('passkey sign-up still signs the new account in', async (t) => {
    mockFetch(t, {
        'POST /auth/passkey/register-options': [200, { options: { publicKey: { challenge: 'AAAA', user: { id: 'dTE' } } }, session_id: 'sess-new' }],
        'POST /auth/passkey/register-verify': [200, { access_token: 'new-token', user: { id: 'u-new' } }],
    })
    const profile = await registerPasskey({ displayName: 'New', email: 'new@example.com' })
    assert.equal(profile.id, 'u-new')
    assert.equal(user.value.id, 'u-new')
})

test('credential changes with the current password adopt the re-issued session', async (t) => {
    user.value = { id: 'u1', email: 'a@example.com' }
    setTokens('old-token')
    const calls = mockFetch(t, {
        'PATCH /auth/me': [200, { access_token: 'rotated-token', user: { id: 'u1', email: 'b@example.com' } }],
        'GET /auth/me': [200, { id: 'u1', email: 'b@example.com' }],
    })
    const updated = await saveAccountChanges({ email: 'b@example.com', displayName: 'A' }, { currentPassword: 'old-password' })
    assert.equal(updated.email, 'b@example.com')
    assert.equal(user.value.email, 'b@example.com')
    const patch = find(calls, 'PATCH /auth/me')
    assert.equal(patch.body.current_password, 'old-password')
    assert.equal(patch.body.reauth_token, undefined)
    assert.ok(!calls.some((c) => c.key.includes('/auth/reauth/')), 'no passkey prompt when a password was given')

    const { api } = await import('../api/client.js')
    await api.get('/auth/me')
    assert.equal(calls.at(-1).headers.Authorization, 'Bearer rotated-token')
})

test('credential changes without a password confirm with a passkey first', async (t) => {
    user.value = { id: 'u1', email: 'a@example.com' }
    setTokens('token-1')
    const calls = mockFetch(t, {
        'GET /auth/passkeys': [200, { passkeys: [{ id: 'pk-1' }] }],
        'POST /auth/reauth/passkey/options': [200, { options: { publicKey: { challenge: 'AAAA' } }, session_id: 'sess-reauth' }],
        'POST /auth/reauth/passkey/verify': [200, { reauth_token: 'proof-1', expires_in: 300 }],
        'PATCH /auth/me': [200, { access_token: 'token-2', user: { id: 'u1', email: 'a@example.com' } }],
    })
    await saveAccountChanges({ password: 'brand-new-password' })
    const verify = find(calls, 'POST /auth/reauth/passkey/verify')
    assert.equal(verify.headers['X-Session-ID'], 'sess-reauth')
    assert.equal(verify.url, '/api/v1/auth/reauth/passkey/verify')
    const patch = find(calls, 'PATCH /auth/me')
    assert.equal(patch.body.reauth_token, 'proof-1')
    assert.equal(patch.body.password, 'brand-new-password')
})

test('profile-only edits skip re-authentication', async (t) => {
    user.value = { id: 'u1', email: 'a@example.com' }
    setTokens('token-1')
    const calls = mockFetch(t, {
        'PATCH /auth/me': [200, { id: 'u1', email: 'a@example.com', display_name: 'New Name' }],
    })
    const updated = await saveAccountChanges({ displayName: 'New Name', email: ' A@Example.com ' })
    assert.equal(updated.display_name, 'New Name')
    assert.equal(calls.length, 1)
    assert.equal(calls[0].body.current_password, undefined)
    assert.equal(changesCredentials({ email: 'other@example.com' }), true)
    assert.equal(changesCredentials({ password: '' }), false)
})

test('isReauthRequired recognizes the server refusal', () => {
    assert.equal(isReauthRequired(new ApiError(403, { detail: 'x', code: 'reauth_required' })), true)
    assert.equal(isReauthRequired(new ApiError(403, { detail: 'x' })), false)
    assert.equal(isReauthRequired(new ApiError(401, { code: 'reauth_required' })), false)
})

test('adding a passkey while signed in fails when the session cannot be restored', async (t) => {
    user.value = { id: 'u1', email: 'a@example.com', display_name: 'A' }
    setTokens('stale-token')
    const calls = mockFetch(t, {
        'POST /auth/refresh': [401, { detail: 'refresh token expired' }],
        'POST /auth/passkey/register-options': [200, { options: { publicKey: { challenge: 'AAAA', user: { id: 'dTE' } } }, session_id: 'sess-reg' }],
    })
    await assert.rejects(registerPasskey({ friendlyName: 'Laptop' }), /Your session expired\. Sign in again to add a passkey\./)
    assert.ok(!calls.some((c) => c.key === 'POST /auth/passkey/register-options'), 'register-options must not run without a session')
})

test('credential changes without a password ask password-only accounts for their current password', async (t) => {
    user.value = { id: 'u1', email: 'a@example.com' }
    setTokens('token-1')
    const calls = mockFetch(t, {
        'GET /auth/passkeys': [200, { passkeys: [] }],
    })
    await assert.rejects(saveAccountChanges({ email: 'b@example.com' }), /Enter your current password to confirm this change\./)
    assert.ok(!calls.some((c) => c.key.includes('/auth/reauth/')), 'no passkey confirmation without registered passkeys')
    assert.ok(!calls.some((c) => c.key === 'PATCH /auth/me'), 'nothing saved without confirmation')
})

test('credential changes without a password still confirm with a passkey when one is registered', async (t) => {
    user.value = { id: 'u1', email: 'a@example.com' }
    setTokens('token-1')
    const calls = mockFetch(t, {
        'GET /auth/passkeys': [200, { passkeys: [{ id: 'pk-1' }] }],
        'POST /auth/reauth/passkey/options': [200, { options: { publicKey: { challenge: 'AAAA' } }, session_id: 'sess-reauth' }],
        'POST /auth/reauth/passkey/verify': [200, { reauth_token: 'proof-1', expires_in: 300 }],
        'PATCH /auth/me': [200, { access_token: 'token-2', user: { id: 'u1', email: 'b@example.com' } }],
    })
    const updated = await saveAccountChanges({ email: 'b@example.com' })
    assert.equal(updated.email, 'b@example.com')
    assert.equal(find(calls, 'PATCH /auth/me').body.reauth_token, 'proof-1')
})

test('password sign-in and registration use the user in the session response', async (t) => {
    const calls = mockFetch(t, {
        'POST /auth/login': [200, { access_token: 'tok-login', user: { id: 'u-login' } }],
        'POST /auth/register': [201, { access_token: 'tok-reg', user: { id: 'u-reg' } }],
    })
    assert.equal((await passwordLogin('a@example.com', 'pw')).id, 'u-login')
    assert.equal(user.value.id, 'u-login')
    assert.equal((await register('b@example.com', 'pw', 'B')).id, 'u-reg')
    assert.equal(user.value.id, 'u-reg')
    assert.equal(find(calls, 'GET /auth/me'), undefined, 'no redundant /auth/me fetch')
})

test('password sign-in falls back to /auth/me when the response has no user', async (t) => {
    const calls = mockFetch(t, {
        'POST /auth/login': [200, { access_token: 'tok-login' }],
        'GET /auth/me': [200, { id: 'u-me' }],
    })
    assert.equal((await passwordLogin('a@example.com', 'pw')).id, 'u-me')
    assert.equal(find(calls, 'GET /auth/me').headers.Authorization, 'Bearer tok-login')
})

test('password sign-in leaves user null and skips favorites sync when /auth/me fallback fails', async (t) => {
    const calls = mockFetch(t, {
        'POST /auth/login': [200, { access_token: 'tok-login' }],
        'GET /auth/me': [500, { error: 'boom' }],
    })
    const originalWarn = console.warn
    console.warn = () => {}
    t.after(() => { console.warn = originalWarn })
    user.value = { id: 'stale' }
    const result = await passwordLogin('a@example.com', 'pw')
    await new Promise((resolve) => setTimeout(resolve, 0))
    assert.equal(result, undefined)
    assert.equal(user.value, null, 'user stays null rather than undefined')
    assert.ok(find(calls, 'GET /auth/me'), 'fallback /auth/me was attempted')
    assert.equal(find(calls, 'GET /auth/favorites'), undefined, 'favorites sync skipped')
})
