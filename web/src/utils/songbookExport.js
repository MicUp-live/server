import { api } from '../api/client.js'
import { fetchCatalogSnapshot } from '../api/catalogSnapshot.js'

/**
 * Loads a search asset (e.g. search.json.gz) with automatic handling
 * for gzipped content across browsers and proxies.
 */
async function loadSearchAsset(url) {
    const res = await fetch(url)
    if (!res.ok) return null

    const contentType = res.headers.get('content-type') || ''
    if (contentType.includes('json')) {
        try {
            const clone = res.clone()
            return await clone.json()
        } catch {
            // Direct json parsing failed, may be raw gzipped bytes
            if (typeof DecompressionStream !== 'undefined') {
                try {
                    const ds = new DecompressionStream('gzip')
                    const stream = res.body.pipeThrough(ds)
                    const text = await new Response(stream).text()
                    return JSON.parse(text)
                } catch {
                    return null
                }
            }
        }
    } else if (typeof DecompressionStream !== 'undefined') {
        try {
            const ds = new DecompressionStream('gzip')
            const stream = res.body.pipeThrough(ds)
            const text = await new Response(stream).text()
            return JSON.parse(text)
        } catch {
            return null
        }
    }

    try {
        return await res.json()
    } catch {
        return null
    }
}

function normalizeStaticSong(s) {
    return {
        song_id: s.song_id || s.id,
        artist: s.artist || '',
        title: s.title || '',
        label: s.label || '',
        genre: s.genre || '',
        disc: s.disc || '',
        source: s.source || '',
        video_url: s.video_url || '',
        is_available: true,
    }
}

function normalizeOverrideSong(changedSong) {
    return {
        ...changedSong,
        song_id: changedSong.song_id || changedSong.ID,
        artist: changedSong.artist || changedSong.Artist || '',
        title: changedSong.title || changedSong.Title || '',
        disc: changedSong.disc || changedSong.Disc || '',
        source: changedSong.source || changedSong.Source || '',
        genre: changedSong.genre || changedSong.Genre || '',
        video_url: changedSong.video_url || changedSong.VideoURL || '',
    }
}

export function applyCatalogOverrides(songs, overrides) {
    const clearIndex = overrides.findLastIndex(change => change.clear)
    const clearTime = overrides[clearIndex]?.updated_at
    const byId = new Map(clearIndex === -1 ? songs.map(song => [song.song_id, song]) : [])
    for (const change of overrides.slice(clearIndex + 1)) {
        if (clearTime && change.updated_at === clearTime) continue
        if (change.deleted) {
            byId.delete(change.song_id)
        } else if (change.song) {
            const song = normalizeOverrideSong(change.song)
            byId.set(song.song_id, { ...byId.get(song.song_id), ...song })
        }
    }
    return [...byId.values()]
}

function extractSearchSongs(searchData) {
    if (Array.isArray(searchData)) return searchData
    return searchData.songs || searchData.tracks || []
}

export async function loadStaticCatalog(manifestUrl) {
    const response = await fetch(manifestUrl)
    if (!response.ok) throw new Error('Could not load the catalog manifest. Try again.')
    const manifest = await response.json()
    if (!manifest.search_path) throw new Error('Could not load the catalog search index. Try again.')

    const searchUrl = manifestUrl.replace(/manifest\.json$/, manifest.search_path)
    const searchData = await loadSearchAsset(searchUrl)
    if (!searchData) throw new Error('Could not load the catalog search index. Try again.')
    return extractSearchSongs(searchData).map(normalizeStaticSong)
}

function compareSongsByArtistAndTitle(a, b) {
    const aArtist = (a.artist || '').toLowerCase()
    const bArtist = (b.artist || '').toLowerCase()
    if (aArtist !== bArtist) return aArtist.localeCompare(bArtist)
    const aTitle = (a.title || a.label || '').toLowerCase()
    const bTitle = (b.title || b.label || '').toLowerCase()
    return aTitle.localeCompare(bTitle)
}

/**
 * Loads one committed base-and-override snapshot. The immutable base can be
 * downloaded after publication advances without mixing it with later overrides.
 */
export async function fetchAllSongsForSongbook(songbook, customApi = api) {
    const path = `/songbooks/${encodeURIComponent(songbook.id)}/managed-manifest`
    const snapshot = await fetchCatalogSnapshot(customApi, path)
    if (snapshot.static_ready && !snapshot.manifest_url) {
        throw new Error('Could not load a complete catalog snapshot. Try again.')
    }
    const base = snapshot.static_ready ? await loadStaticCatalog(snapshot.manifest_url) : []
    const hidden = Array.isArray(snapshot.hidden_songs)
        ? snapshot.hidden_songs.map(s => ({ ...normalizeOverrideSong(s), is_available: false }))
        : []
    return applyCatalogOverrides([...base, ...hidden], snapshot.overrides).sort(compareSongsByArtistAndTitle)
}

/**
 * Formats a list of song objects into RFC-4180 compliant CSV string with UTF-8 BOM.
 */
export function generateSongbookCSV(songList) {
    const csvHeader = 'Artist,Title,Disc,Source,Genre,Video URL\r\n'
    const csvRows = (songList || []).map(s => {
        const escape = val => `"${(val || '').replace(/"/g, '""')}"`
        return `${escape(s.artist)},${escape(s.title || s.label)},${escape(s.disc)},${escape(s.source)},${escape(s.genre)},${escape(s.video_url)}`
    }).join('\r\n')

    return '\uFEFF' + csvHeader + csvRows
}

/**
 * Triggers a client-side file download of CSV content.
 */
export function downloadCSV(csvContent, filename) {
    if (typeof document === 'undefined' || typeof Blob === 'undefined' || typeof URL === 'undefined') {
        return
    }
    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
}
