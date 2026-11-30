import { test } from 'node:test'
import assert from 'node:assert/strict'
import { countLabel } from './plural.js'

test('countLabel pluralizes by count', () => {
    assert.equal(countLabel(1, 'result'), '1 result')
    assert.equal(countLabel(0, 'result'), '0 results')
    assert.equal(countLabel(2, 'song'), '2 songs')
    assert.equal(countLabel(1, 'match', 'matches'), '1 match')
})
