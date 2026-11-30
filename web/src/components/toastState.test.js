import { test } from 'node:test'
import assert from 'node:assert/strict'
import { toasts, showToast, dismissToast } from './toastState.js'

test('keyed toasts replace instead of stacking', () => {
    toasts.value = []
    showToast('You are #3', 'info', { key: 'queue-state', duration: 0 })
    showToast('You are on deck', 'info', { key: 'queue-state', duration: 0 })
    assert.equal(toasts.value.length, 1)
    assert.equal(toasts.value[0].message, 'You are on deck')
    dismissToast('queue-state')
    assert.equal(toasts.value.length, 0)
})

test('region keeps at most three toasts', () => {
    toasts.value = []
    for (let i = 0; i < 5; i++) showToast(`t${i}`, 'info', { duration: 0 })
    assert.deepEqual(toasts.value.map(t => t.message), ['t2', 't3', 't4'])
    toasts.value = []
})

test('untyped toasts default to success', () => {
    toasts.value = []
    showToast('Saved', undefined, { duration: 0 })
    assert.equal(toasts.value[0].type, 'success')
    toasts.value = []
})

test('show-status key keeps only the latest transition', async () => {
    const { TOAST_KEYS } = await import('./toastState.js')
    toasts.value = []
    showToast('This show has ended.', 'info', { key: TOAST_KEYS.showStatus, duration: 0 })
    showToast('The show has reopened.', 'success', { key: TOAST_KEYS.showStatus, duration: 0 })
    assert.deepEqual(toasts.value.map(t => t.message), ['The show has reopened.'])
    toasts.value = []
})
