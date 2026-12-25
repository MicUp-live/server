/**
 * Optimistic concurrency (expected_queue_version) and idempotency helpers for
 * host queue mutations (TASKS M2).
 */

export const QUEUE_CONFLICT_MESSAGE = 'Queue changed on another device — refreshed. Please try again.'

function formatUUIDv4(bytes) {
    bytes[6] = (bytes[6] & 0x0f) | 0x40
    bytes[8] = (bytes[8] & 0x3f) | 0x80
    const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
    return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

/**
 * Generates a cryptographically random RFC 4122 v4 UUID accepted by server
 * `uuid.Parse` in both secure contexts (`crypto.randomUUID`) and non-HTTPS LAN
 * contexts (`crypto.getRandomValues`). Returns '' if Web Crypto is unavailable.
 */
export function generateIdempotencyKey(cryptoObj = typeof crypto !== 'undefined' ? crypto : null) {
    if (cryptoObj && typeof cryptoObj.randomUUID === 'function') {
        return cryptoObj.randomUUID()
    }
    if (cryptoObj && typeof cryptoObj.getRandomValues === 'function') {
        const bytes = new Uint8Array(16)
        cryptoObj.getRandomValues(bytes)
        return formatUUIDv4(bytes)
    }
    return ''
}

/**
 * Advances a queueVersion ref monotonically so out-of-order polls or 409
 * responses from concurrent actions never regress the local version backwards.
 */
export function advanceQueueVersionRef(ref, next) {
    if (!ref || !Number.isInteger(next) || next < 0) return
    ref.current = ref.current === null ? next : Math.max(ref.current, next)
}

export function buildFencedMutationOptions(queueVersion, keyFactory = generateIdempotencyKey) {
    const hasVersion = Number.isInteger(queueVersion) && queueVersion >= 0
    const key = keyFactory()
    return {
        versionField: hasVersion ? { expected_queue_version: queueVersion } : {},
        headers: key ? { 'Idempotency-Key': key } : undefined,
        sentVersion: hasVersion ? queueVersion : null,
    }
}

export function isQueueVersionConflict(err) {
    if (!err || err.status !== 409) return false
    if (err.data?.error === 'queue_version_conflict') return true
    return Number.isInteger(err.data?.current_queue_version) || Number.isInteger(err.data?.queue_version)
}

export function extractConflictQueueVersion(err) {
    if (Number.isInteger(err?.data?.current_queue_version)) {
        return err.data.current_queue_version
    }
    if (Number.isInteger(err?.data?.queue_version)) {
        return err.data.queue_version
    }
    return null
}

/**
 * Executes a host queue mutation with expected_queue_version + Idempotency-Key.
 * Advances the local version on success so chained mutations (such as Next
 * Singer's complete + call-to-stage) stay fenced, and refreshes on 409 conflict.
 */
export async function executeFencedMutation({
    run,
    getQueueVersion,
    setQueueVersion,
    onConflict,
    keyFactory = generateIdempotencyKey,
}) {
    const opts = buildFencedMutationOptions(getQueueVersion?.(), keyFactory)
    try {
        const result = await run(opts)
        if (Number.isInteger(result?.queue_version)) {
            setQueueVersion?.(result.queue_version)
        } else if (opts.sentVersion !== null) {
            setQueueVersion?.(opts.sentVersion + 1)
        }
        return { ok: true, result, conflict: false }
    } catch (err) {
        if (isQueueVersionConflict(err)) {
            const current = extractConflictQueueVersion(err)
            if (current !== null) {
                setQueueVersion?.(current)
            }
            onConflict?.(err, current)
            return { ok: false, error: err, conflict: true }
        }
        return { ok: false, error: err, conflict: false }
    }
}
