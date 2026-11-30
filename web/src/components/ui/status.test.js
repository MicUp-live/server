import { test } from 'node:test'
import assert from 'node:assert/strict'
import { STATUS, statusFor, splitStage, positionLabel } from './status.js'

test('statusFor maps backend statuses to one vocabulary', () => {
    assert.equal(statusFor({ status: 'pending' }).label, 'PENDING')
    assert.equal(statusFor({ status: 'up_next' }).label, 'ON STAGE')
    assert.equal(statusFor({ status: 'completed' }).label, 'DONE')
    assert.equal(statusFor({ status: 'rejected' }).label, 'DECLINED')
    assert.equal(statusFor({ status: 'accepted' }, 0), STATUS.ondeck)
    assert.equal(statusFor({ status: 'accepted' }, 3), STATUS.waiting)
    assert.equal(statusFor({ status: 'accepted' }), STATUS.waiting)
})

test('splitStage never promotes a waiting singer to on stage', () => {
    const queue = [
        { id: 'a', status: 'accepted' },
        { id: 'b', status: 'accepted' },
    ]
    const { onStage, line } = splitStage(queue)
    assert.deepEqual(onStage, [])
    assert.deepEqual(line.map(i => i.id), ['a', 'b'])
})

test('splitStage separates called singers from the line regardless of rank', () => {
    const queue = [
        { id: 'a', status: 'accepted' },
        { id: 'b', status: 'up_next' },
        { id: 'c', status: 'accepted' },
        { id: 'd', status: 'completed' },
    ]
    const { onStage, line } = splitStage(queue)
    assert.deepEqual(onStage.map(i => i.id), ['b'])
    assert.deepEqual(line.map(i => i.id), ['a', 'c'])
})

test('positionLabel', () => {
    assert.equal(positionLabel(1), '#1')
    assert.equal(positionLabel(0), '')
    assert.equal(positionLabel(undefined), '')
})
