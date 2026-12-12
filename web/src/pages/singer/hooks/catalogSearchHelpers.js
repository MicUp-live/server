import {
    firstAvailableLetter,
    loadCatalogManifest,
    createCatalogWorker,
} from '../../../api/catalogAssets.js'
import { showToast } from '../../../components/toastState.js'
import { normalizeString, isFavoriteArtist } from '../../../utils/favoritesStore.js'
import { groupSongVersions } from '../utils/groupSongVersions.js'
import {
    getLetterBucket,
    buildOverlayCatalog,
} from '../utils/overlayCatalog.js'

/**
 * Builds the optional query string for public catalog requests.
 */
export function buildCatalogQueryString(eventCode, eventId) {
    const queryParams = new URLSearchParams()
    if (eventCode) queryParams.set('code', eventCode)
    if (eventId) queryParams.set('event', eventId)
    const serialized = queryParams.toString()
    return serialized ? `?${serialized}` : ''
}

/**
 * Loads an overlay-only catalog when static assets are not yet ready.
 */
export function resolveOverlayCatalog({ resolution, isCancelled, setters }) {
    if (!resolution?.overlay_ready) {
        throw new Error('This catalog is still being prepared. Please try again shortly.')
    }
    const overlay = buildOverlayCatalog(resolution.overrides)
    if (isCancelled()) return
    setters.setPublicOverrides(overlay.loadedOverrides)
    setters.setCatalogName(resolution.name || 'Songbook')
    setters.setAllSongs(overlay.songs)
    setters.setTotalSongs(overlay.totalSongs)
    setters.setActiveLetter(overlay.firstLetter || 'A')
    if (overlay.firstArtistLetter) setters.setActiveArtistLetter(overlay.firstArtistLetter)
}

/**
 * Loads the static manifest and optional public overrides; letter tracks are
 * served from the background search worker once search.json.gz is indexed.
 */
export async function loadStaticInitialShard({ resolution, isCancelled }) {
    const manifest = await loadCatalogManifest(resolution.manifest_url)
    if (isCancelled()) return null
    const baseDir = resolution.manifest_url.substring(0, resolution.manifest_url.lastIndexOf('/') + 1)
    manifest._baseDir = baseDir
    const letter = firstAvailableLetter(manifest) || 'A'
    return {
        manifest,
        baseDir,
        letter,
        songs: [],
        loadedOverrides: resolution.overrides,
    }
}

/**
 * Initializes the background search worker for a static catalog.
 */
export function initCatalogSearchWorker({
    baseDir,
    manifest,
    overrides,
    workerRef,
    isCancelled,
    onReady,
    onError,
    setIndexing,
}) {
    const worker = createCatalogWorker()
    if (!worker) {
        if (!isCancelled()) onError?.()
        return false
    }
    workerRef.current = worker
    setIndexing(true)
    worker.init(baseDir + (manifest.search_path || 'search.json.gz'), overrides)
        .then((res) => {
            if (isCancelled()) return
            onReady(res)
        })
        .catch((err) => {
            console.error('Failed to init catalog worker:', err)
            if (!isCancelled()) {
                showToast('Full search is temporarily unavailable', 'error')
                onError?.(err)
            }
        })
        .finally(() => {
            if (!isCancelled()) setIndexing(false)
        })
    return true
}

function sortArtistGroups(groups) {
    return groups.sort((a, b) => {
        if (a.isFav && !b.isFav) return -1
        if (!a.isFav && b.isFav) return 1
        return a.artist.localeCompare(b.artist, undefined, { sensitivity: 'base' })
    })
}

/**
 * Builds artist groups from the search worker's artist index.
 */
export function buildWorkerArtistGroups({
    workerArtists,
    artistSearchResults,
    isSearching,
    activeArtistFilter,
    activeArtistLetter,
    expandedArtistSongs,
}) {
    let list = isSearching ? artistSearchResults : workerArtists
    if (activeArtistFilter) {
        const normFilter = normalizeString(activeArtistFilter)
        list = list.filter(a => a.norm === normFilter)
    } else if (!isSearching) {
        list = list.filter(a => getLetterBucket(a.artist) === activeArtistLetter)
    }
    const groups = list.map(item => ({
        artist: item.artist,
        norm: item.norm,
        count: item.count,
        songs: expandedArtistSongs[item.norm] || [],
        isFav: isFavoriteArtist(item.artist),
        matchedBySong: item.matchedBySong,
    }))
    return isSearching ? groups : sortArtistGroups(groups)
}

/**
 * Builds artist groups directly from loaded song entries.
 */
export function buildSongArtistGroups({
    allSongs,
    searchResults,
    isSearching,
    activeArtistFilter,
    activeArtistLetter,
}) {
    let songsToGroup = isSearching ? searchResults : allSongs
    if (activeArtistFilter) {
        const normFilter = normalizeString(activeArtistFilter)
        songsToGroup = songsToGroup.filter(s => normalizeString(s.artist) === normFilter)
    } else if (!isSearching) {
        songsToGroup = songsToGroup.filter(s => getLetterBucket(s.artist) === activeArtistLetter)
    }

    const map = new Map()
    for (const song of songsToGroup) {
        const artist = (song.artist || 'Unknown Artist').trim()
        const norm = normalizeString(artist)
        if (!map.has(norm)) {
            map.set(norm, {
                artist,
                norm,
                count: 0,
                songs: [],
                isFav: isFavoriteArtist(artist),
            })
        }
        map.get(norm).count++
        map.get(norm).songs.push(song)
    }

    const groups = Array.from(map.values()).map(g => {
        const grouped = groupSongVersions(g.songs)
        return { ...g, songs: grouped, count: grouped.length }
    })
    return isSearching ? groups : sortArtistGroups(groups)
}
