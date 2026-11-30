import { test } from 'node:test'
import assert from 'node:assert/strict'
import { sortTicketsByPosition } from './ticketOrder.js'

test('tickets sort by stage, then queue position, then pending', () => {
    const queue = [
        { id: 'x', status: 'up_next' },
        { id: 'a', status: 'accepted' },
        { id: 'o', status: 'accepted' },
        { id: 'b', status: 'accepted' },
    ]
    const mine = [
        { id: 'p1', status: 'pending' },
        { id: 'b', status: 'accepted' },
        { id: 'p2', status: 'pending' },
        { id: 'a', status: 'accepted' },
        { id: 'x', status: 'up_next' },
    ]
    assert.deepEqual(sortTicketsByPosition(mine, queue).map(r => r.id), ['x', 'a', 'b', 'p1', 'p2'])
})
