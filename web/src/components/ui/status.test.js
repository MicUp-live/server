import test from 'node:test'
import assert from 'node:assert/strict'
import { STATUS, statusFor } from './status.js'

test('statusFor maps every backend request status, including archived', () => {
    assert.equal(statusFor({ status: 'pending' }), STATUS.pending)
    assert.equal(statusFor({ status: 'up_next' }), STATUS.onstage)
    assert.equal(statusFor({ status: 'completed' }), STATUS.done)
    assert.equal(statusFor({ status: 'rejected' }), STATUS.declined)
    assert.equal(statusFor({ status: 'cancelled' }), STATUS.cancelled)
    assert.equal(statusFor({ status: 'archived' }), STATUS.archived)
    assert.equal(statusFor({ status: 'accepted' }, 0), STATUS.ondeck)
    assert.equal(statusFor({ status: 'accepted' }, 2), STATUS.waiting)
})

test('archived requests are never shown as waiting or done', () => {
    const shown = statusFor({ status: 'archived' })
    assert.notEqual(shown, STATUS.waiting)
    assert.notEqual(shown, STATUS.done)
    assert.equal(shown.label, 'ARCHIVED')
})
