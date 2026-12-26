import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import {
    ALL_DEVELOPER_SCOPES,
    HOSTER_PAT_SCOPES,
    PAT_PRESETS,
    getPresetById,
    formatImportJobSummary,
} from './developerKeyPresets.js'

describe('developerKeyPresets', () => {
    it('defines the exact 6 scopes required by MicUp Hoster desktop', () => {
        const hoster = getPresetById('hoster')
        assert.match(hoster.title, /MicUp Hoster/)
        assert.deepEqual(hoster.scopes, [
            'events:read',
            'events:write',
            'requests:read',
            'requests:write',
            'catalogs:read',
            'catalogs:write',
        ])
        assert.deepEqual(HOSTER_PAT_SCOPES, hoster.scopes)
        assert.deepEqual(ALL_DEVELOPER_SCOPES.map((s) => s.id), HOSTER_PAT_SCOPES)
    })

    it('keeps queue default least-privilege and pull preset read-only', () => {
        const queue = getPresetById('queue')
        assert.deepEqual(queue.scopes, ['events:read', 'requests:read', 'requests:write'])

        const pull = getPresetById('catalog_pull')
        assert.deepEqual(pull.scopes, ['events:read', 'catalogs:read'])
        assert.equal(PAT_PRESETS.length, 3)
    })

    it('formats completed and failed import jobs cleanly', () => {
        const done = formatImportJobSummary({
            status: 'completed',
            processed_songs: 12500,
            total_songs: 12500,
            completed_at: '2026-12-26T18:00:00Z',
        })
        assert.equal(done.label, 'Completed')
        assert.equal(done.tone, 'success')
        assert.equal(done.isoTime, '2026-12-26T18:00:00Z')
        assert.ok(done.formattedTime.length > 0)
        assert.equal(done.processedSongs, 12500)

        const failed = formatImportJobSummary({
            status: 'failed',
            processed_songs: 0,
            total_songs: 100,
            updated_at: '2026-12-26T18:05:00Z',
            error: 'invalid import manifest JSON',
        })
        assert.equal(failed.label, 'Failed')
        assert.equal(failed.tone, 'error')
        assert.equal(failed.error, 'invalid import manifest JSON')
    })
})
