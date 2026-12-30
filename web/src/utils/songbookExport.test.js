import test from 'node:test'
import assert from 'node:assert/strict'
import zlib from 'node:zlib'
import {
    fetchAllSongsForSongbook,
    generateSongbookCSV,
    downloadCSV
} from './songbookExport.js'

test('generateSongbookCSV formats songs into CSV with escaping, source, video_url, and BOM', () => {
    const songs = [
        { artist: 'Queen', title: 'Bohemian Rhapsody', disc: 'SC8100-01', source: 'Sound Choice', genre: 'Rock', video_url: 'https://youtu.be/abc' },
        { artist: 'AC/DC', title: 'You Shook Me "All Night" Long', disc: 'CDG-1', genre: 'Hard Rock' },
        { artist: 'Prince', label: '1999', disc: '', genre: 'Pop' }, // label fallback when title is missing
    ]

    const csv = generateSongbookCSV(songs)
    assert.ok(csv.startsWith('\uFEFFArtist,Title,Disc,Source,Genre,Video URL\r\n'))
    assert.ok(csv.includes('"Queen","Bohemian Rhapsody","SC8100-01","Sound Choice","Rock","https://youtu.be/abc"'))
    assert.ok(csv.includes('"AC/DC","You Shook Me ""All Night"" Long","CDG-1","","Hard Rock",""'))
    assert.ok(csv.includes('"Prince","1999","","","Pop",""'))
})

test('fetchAllSongsForSongbook reads a large overlay-only snapshot in one request', async () => {
    const songbook = { id: 'sb-uncompiled', name: 'Large Songbook' }
    const paths = []
    const mockApi = {
        get: async path => {
            paths.push(path)
            return {
                static_ready: false,
                overrides: Array.from({ length: 6234 }, (_, i) => ({
                    song_id: `song-${i}`,
                    song: { song_id: `song-${i}`, artist: 'Artist', title: `Title ${i}` },
                })),
            }
        },
    }

    const all = await fetchAllSongsForSongbook(songbook, mockApi)
    assert.equal(all.length, 6234)
    assert.deepEqual(paths, ['/songbooks/sb-uncompiled/managed-manifest?include_overrides=true'])
})

test('fetchAllSongsForSongbook rejects an incomplete snapshot or a failed asset', async () => {
    const songbook = { id: 'sb-unavailable' }
    await assert.rejects(
        fetchAllSongsForSongbook(songbook, { get: async () => ({ static_ready: true }) }),
        /complete catalog snapshot/
    )
    const originalFetch = global.fetch
    try {
        global.fetch = async () => new Response('', { status: 503 })
        await assert.rejects(
            fetchAllSongsForSongbook(songbook, {
                get: async () => ({ static_ready: true, manifest_url: '/catalogs/unavailable/manifest.json', overrides: [] }),
            }),
            /load the catalog manifest/
        )
    } finally {
        global.fetch = originalFetch
    }
})

test('fetchAllSongsForSongbook clears older and same-time changes while keeping later additions', async () => {
    const clearAt = '2026-11-30T19:00:00.000001Z'
    const oldAt = '2026-11-30T19:00:00Z'
    const newAt = '2026-11-30T19:00:00.000002Z'
    const add = (id, updated_at) => ({
        song_id: id, updated_at, song: { song_id: id, artist: 'Artist', title: id },
    })
    const all = await fetchAllSongsForSongbook({ id: 'clear-test' }, {
        get: async () => ({
            static_ready: false,
            overrides: [add('old', oldAt), { song_id: '__clear__', clear: true, updated_at: clearAt },
                add('same-time', clearAt), add('new', newAt)],
        }),
    })
    assert.deepEqual(all.map(song => song.song_id), ['new'])
})

test('fetchAllSongsForSongbook loads static catalog asset and merges catalog overrides', async () => {
    const songbook = { id: 'sb-static', name: 'Static Songbook' }
    const staticSongs = [
        { song_id: 's-1', artist: 'Beatles', title: 'Hey Jude', disc: 'CD1', genre: 'Rock' },
        { song_id: 's-2', artist: 'Beatles', title: 'Yesterday', disc: 'CD1', genre: 'Rock' },
        { song_id: 's-3', artist: 'Queen', title: 'Radio Ga Ga', disc: 'CD2', genre: 'Rock' },
    ]
    const gzipped = zlib.gzipSync(JSON.stringify({ songs: staticSongs }))

    const originalFetch = global.fetch
    try {
        global.fetch = async (url) => {
            if (url === '/catalogs/cat-v1/manifest.json') {
                return {
                    ok: true,
                    json: async () => ({ search_path: 'search.json.gz', total: 3 })
                }
            }
            if (url === '/catalogs/cat-v1/search.json.gz') {
                return new Response(gzipped, {
                    status: 200,
                    headers: { 'Content-Type': 'application/gzip' }
                })
            }
            throw new Error('Unexpected fetch: ' + url)
        }

        const mockApi = {
            get: async (path) => {
                if (path === `/songbooks/${songbook.id}/managed-manifest?include_overrides=true`) {
                    return { static_ready: true, manifest_url: '/catalogs/cat-v1/manifest.json', overrides: [
                        // Delete s-2
                        { song_id: 's-2', deleted: true },
                        // Add s-4
                        { song_id: 's-4', song: { song_id: 's-4', artist: 'ABBA', title: 'Dancing Queen', disc: 'D1', genre: 'Disco' } },
                        // Edit s-1
                        { song_id: 's-1', song: { song_id: 's-1', artist: 'The Beatles', title: 'Hey Jude (Remastered)', disc: 'CD1', genre: 'Classic Rock' } }
                    ] }
                }
                throw new Error('Unexpected path: ' + path)
            }
        }

        const all = await fetchAllSongsForSongbook(songbook, mockApi)
        assert.equal(all.length, 3)

        // Verify s-2 was deleted
        assert.equal(all.some(s => s.song_id === 's-2'), false)

        // Verify s-4 was added (and sorted first because ABBA < Beatles < Queen)
        assert.equal(all[0].artist, 'ABBA')
        assert.equal(all[0].title, 'Dancing Queen')

        // Verify s-1 was updated
        const s1 = all.find(s => s.song_id === 's-1')
        assert.ok(s1)
        assert.equal(s1.artist, 'The Beatles')
        assert.equal(s1.title, 'Hey Jude (Remastered)')
        assert.equal(s1.genre, 'Classic Rock')
    } finally {
        global.fetch = originalFetch
    }
})

test('downloadCSV does not crash when document is undefined', () => {
    assert.doesNotThrow(() => {
        downloadCSV('test,csv', 'test.csv')
    })
})

test('fetchAllSongsForSongbook restarts a changed continuation without mixing revisions', async () => {
    const paths = []
    const change = id => ({ song_id: id, song: { song_id: id, title: id } })
    const api = {
        async get(path) {
            paths.push(path)
            if (paths.length === 1) {
                return { static_ready: false, overrides: [change('old')], snapshot_revision: 'old', next_override_offset: 1 }
            }
            if (paths.length === 2) {
                throw Object.assign(new Error('Catalog changed'), { status: 409 })
            }
            return { static_ready: false, overrides: [change('new')], snapshot_revision: 'new' }
        },
    }

    const songs = await fetchAllSongsForSongbook({ id: 'changed' }, api)
    assert.deepEqual(songs.map(song => song.song_id), ['new'])
    assert.match(paths[1], /override_offset=1&snapshot_revision=old$/)
    assert.equal(paths[2], paths[0])
})

test('applyCatalogOverrides preserves hidden songs for hosts while applyPublicOverrides hides them from singers', async () => {
    const { applyCatalogOverrides } = await import('./songbookExport.js')
    const { applyPublicOverrides } = await import('../pages/singer/utils/overlayCatalog.js')
    const base = [{ song_id: 's1', artist: 'Queen', title: 'Bohemian Rhapsody', is_available: true }]
    const overrides = [{ song_id: 's1', song: { song_id: 's1', artist: 'Queen', title: 'Bohemian Rhapsody', is_available: false } }]

    const hostSongs = applyCatalogOverrides(base, overrides)
    assert.equal(hostSongs.length, 1)
    assert.equal(hostSongs[0].is_available, false)

    const singerSongs = applyPublicOverrides(base, overrides)
    assert.equal(singerSongs.length, 0)
})
