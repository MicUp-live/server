import { signal } from '@preact/signals'

export const toasts = signal([])

/** Shared toast keys: one visible toast per key, newest wins. */
export const TOAST_KEYS = {
    showStatus: 'show-status',
    singerAction: 'singer-action',
    requestSubmit: 'request-submit',
    queueState: 'singer-queue-state',
}

const timers = new Map()
const MAX_VISIBLE = 3

function scheduleRemoval(id, duration) {
    if (timers.has(id)) clearTimeout(timers.get(id))
    if (!(duration > 0)) return
    timers.set(id, setTimeout(() => {
        timers.delete(id)
        toasts.value = toasts.value.filter(t => t.id !== id)
    }, duration))
}

/**
 * Show a toast in the shared region.
 *
 * @param {string} message
 * @param {'info'|'success'|'warning'|'error'|'stage'} [type]
 *   Defaults to 'success': most untyped calls confirm something the user did.
 * @param {{ key?: string, duration?: number }} [options]
 *   `key` makes the toast replace any visible toast with the same key, so a
 *   state toast (e.g. "on deck") never stacks or goes stale; dismiss it with
 *   `dismissToast(key)` when the state changes.
 */
export function showToast(message, type = 'success', options = {}) {
    const { key = null } = options
    const duration = options.duration ?? ((type === 'error' || type === 'warning') ? 6000 : 4000)
    const existing = key ? toasts.value.find(t => t.key === key) : null
    const id = existing ? existing.id : Date.now() + Math.random()
    const toast = { id, key, message, type }

    const rest = toasts.value.filter(t => t.id !== id)
    const next = [...rest, toast]
    toasts.value = next.length > MAX_VISIBLE ? next.slice(next.length - MAX_VISIBLE) : next
    scheduleRemoval(id, duration)
    return id
}

/** Remove a toast by its key or id. */
export function dismissToast(keyOrId) {
    const match = toasts.value.find(t => t.key === keyOrId || t.id === keyOrId)
    if (!match) return
    if (timers.has(match.id)) {
        clearTimeout(timers.get(match.id))
        timers.delete(match.id)
    }
    toasts.value = toasts.value.filter(t => t.id !== match.id)
}
