import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import {
    advanceQueueVersionRef,
    buildFencedMutationOptions,
    executeFencedMutation,
    generateIdempotencyKey,
    isQueueVersionConflict,
} from './hostQueueLocking.js'

const UUID_V4_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i

describe('hostQueueLocking (M2 optimistic concurrency)', () => {
    it('generates valid RFC 4122 v4 UUIDs via randomUUID or getRandomValues and omits header without Web Crypto', () => {
        assert.match(generateIdempotencyKey(), UUID_V4_RE)
        const noRandomUUID = {
            getRandomValues(arr) {
                for (let i = 0; i < arr.length; i++) arr[i] = (i * 17 + 3) & 0xff
                return arr
            },
        }
        assert.match(generateIdempotencyKey(noRandomUUID), UUID_V4_RE)
        assert.equal(generateIdempotencyKey(null), '')
        assert.equal(buildFencedMutationOptions(1, () => '').headers, undefined)
    })

    it('sends expected_queue_version and Idempotency-Key and advances version monotonically', async () => {
        const ref = { current: 7 }
        const captured = []
        let keySeq = 0
        const keyFactory = () => `idem-${++keySeq}`

        const first = await executeFencedMutation({
            run: async ({ versionField, headers }) => {
                captured.push({ versionField, headers })
                return { id: 'req-1', status: 'completed' }
            },
            getQueueVersion: () => ref.current,
            setQueueVersion: (v) => advanceQueueVersionRef(ref, v),
            keyFactory,
        })
        assert.equal(first.ok, true)
        assert.equal(ref.current, 8)
        assert.deepEqual(captured[0], {
            versionField: { expected_queue_version: 7 },
            headers: { 'Idempotency-Key': 'idem-1' },
        })

        // Second chained mutation (e.g. Next Singer: complete -> up_next) sends version 8
        const second = await executeFencedMutation({
            run: async ({ versionField, headers }) => {
                captured.push({ versionField, headers })
                return { id: 'req-2', status: 'up_next', queue_version: 10 }
            },
            getQueueVersion: () => ref.current,
            setQueueVersion: (v) => advanceQueueVersionRef(ref, v),
            keyFactory,
        })
        assert.equal(second.ok, true)
        assert.equal(ref.current, 10)
        assert.deepEqual(captured[1], {
            versionField: { expected_queue_version: 8 },
            headers: { 'Idempotency-Key': 'idem-2' },
        })

        // Out-of-order stale version must never regress ref.current backwards
        advanceQueueVersionRef(ref, 8)
        assert.equal(ref.current, 10)
    })

    it('handles 409 queue_version_conflict by syncing current version and triggering conflict refresh', async () => {
        const ref = { current: 5 }
        let conflictCalls = 0
        let refreshedVersion = null

        const outcome = await executeFencedMutation({
            run: async () => {
                const err = new Error('queue version conflict')
                err.status = 409
                err.data = {
                    error: 'queue_version_conflict',
                    expected_queue_version: 5,
                    current_queue_version: 9,
                }
                throw err
            },
            getQueueVersion: () => ref.current,
            setQueueVersion: (v) => advanceQueueVersionRef(ref, v),
            onConflict: (_err, current) => {
                conflictCalls++
                refreshedVersion = current
            },
            keyFactory: () => 'idem-conflict',
        })

        assert.equal(outcome.ok, false)
        assert.equal(outcome.conflict, true)
        assert.equal(conflictCalls, 1)
        assert.equal(refreshedVersion, 9)
        assert.equal(ref.current, 9)
    })

    it('distinguishes non-conflict errors from queue_version_conflict and omits version when unset', async () => {
        const opts = buildFencedMutationOptions(null, () => 'idem-null')
        assert.deepEqual(opts.versionField, {})
        assert.deepEqual(opts.headers, { 'Idempotency-Key': 'idem-null' })
        assert.equal(isQueueVersionConflict({ status: 409, data: { error: 'other_conflict' } }), false)
        assert.equal(isQueueVersionConflict({ status: 500, data: { error: 'queue_version_conflict' } }), false)
    })
})
