import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import {
    buildCatalogVersionIndex,
    resolveRequestVersions,
    extractPlaybackStamp,
    formatVersionSummary,
} from './useEventCatalogVersions.js'

describe('useEventCatalogVersions pure helpers', () => {
    const sampleSongs = [
        { id: 'trk-sc', artist: 'Journey', title: "Don't Stop Believin'", disc: 'SC8101-02', source: 'Sound Choice' },
        { id: 'trk-sf', artist: 'Journey', title: "Don't Stop Believin'", disc: 'SF042-05', source: 'Sunfly' },
        { id: 'trk-solo', artist: 'Toto', title: 'Africa', disc: 'CB3001-01', source: 'Chartbuster' },
    ]

    it('resolves singer-selected track and sibling versions', () => {
        const index = buildCatalogVersionIndex(sampleSongs)
        const req = {
            id: 'req-1',
            song_id: 'trk-sc',
            song_artist: 'Journey',
            song_title: "Don't Stop Believin'",
            is_write_in: false,
        }

        const resolved = resolveRequestVersions(req, index)
        assert.equal(resolved.versions.length, 2)
        assert.equal(resolved.activeTrack?.id, 'trk-sc')
        assert.equal(resolved.singerSelected, true)
        assert.equal(
            formatVersionSummary(resolved.activeTrack, resolved.versions, resolved.singerSelected),
            'SC8101-02 • Sound Choice • Singer Selected',
        )

        // Host overrides version inline -> singerSelected becomes false and stamp uses host choice
        const hostOverride = resolveRequestVersions(req, index, 'trk-sf')
        assert.equal(hostOverride.activeTrack?.id, 'trk-sf')
        assert.equal(hostOverride.singerSelected, false)
        assert.deepEqual(extractPlaybackStamp(hostOverride.activeTrack, hostOverride.versions), {
            song_id: 'trk-sf',
            played_disc: 'SF042-05',
            played_brand: 'Sunfly',
        })
    })

    it('returns empty resolution for write-in requests', () => {
        const index = buildCatalogVersionIndex(sampleSongs)
        const resolved = resolveRequestVersions(
            { id: 'req-2', song_artist: 'Journey', song_title: "Don't Stop Believin'", is_write_in: true },
            index,
        )
        assert.equal(resolved.versions.length, 0)
        assert.equal(resolved.activeTrack, null)
        assert.equal(resolved.singerSelected, false)
    })
})
