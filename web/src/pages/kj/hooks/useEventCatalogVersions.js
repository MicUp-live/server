import { useState, useEffect, useCallback } from 'preact/hooks'
import { api } from '../../../api/client.js'
import { fetchCatalogSnapshot } from '../../../api/catalogSnapshot.js'
import { applyCatalogOverrides, loadStaticCatalog } from '../../../utils/songbookExport.js'
import { describeVersion, formatVersionLabel } from '../../singer/utils/groupSongVersions.js'

const EMPTY_INDEX = { byId: new Map(), byKey: new Map() }

export function normalizeSongKey(artist = '', title = '') {
    const clean = (s) => String(s || '')
        .toLowerCase()
        .replace(/[^\p{L}\p{N}]+/gu, ' ')
        .trim()
    return `${clean(artist)}:::${clean(title)}`
}

function normalizeTrack(s) {
    const id = s?.song_id || s?.id || ''
    return {
        ...s,
        id,
        song_id: id,
        artist: s?.artist || '',
        title: s?.title || s?.label || '',
        disc: s?.disc || '',
        source: s?.source || '',
    }
}

export function buildCatalogVersionIndex(songs = []) {
    const byId = new Map()
    const byKey = new Map()
    for (const raw of songs || []) {
        const track = normalizeTrack(raw)
        if (track.id) {
            byId.set(track.id, track)
        }
        const key = normalizeSongKey(track.artist, track.title)
        if (!key || key === ':::') continue
        let bucket = byKey.get(key)
        if (!bucket) {
            bucket = []
            byKey.set(key, bucket)
        }
        bucket.push(track)
    }
    return { byId, byKey }
}

export function resolveRequestVersions(req, index = EMPTY_INDEX, hostSelectedSongId = '') {
    if (!req || req.is_write_in || !index) {
        return { versions: [], activeTrack: null, singerSelected: false }
    }
    const key = normalizeSongKey(req.song_artist, req.song_title)
    const keyMatches = index.byKey?.get(key) || []
    const singerTrack = req.song_id ? (index.byId?.get(req.song_id) || null) : null
    const versions = singerTrack && !keyMatches.some(v => v.id === singerTrack.id)
        ? [singerTrack, ...keyMatches]
        : keyMatches

    const hostTrack = hostSelectedSongId ? (index.byId?.get(hostSelectedSongId) || null) : null
    const activeTrack = hostTrack || singerTrack || versions[0] || null
    const singerSelected = Boolean(singerTrack && (!hostTrack || hostTrack.id === singerTrack.id))

    return { versions, activeTrack, singerSelected }
}

export function extractPlaybackStamp(track, allVersions = []) {
    if (!track) return null
    const info = describeVersion(track, 0, allVersions)
    const played_disc = (info.disc || '').trim()
    const played_brand = (info.provider || '').trim()
    const song_id = (track.id || '').trim()
    if (!played_disc && !played_brand && !song_id) return null
    return {
        ...(song_id ? { song_id } : {}),
        ...(played_disc ? { played_disc } : {}),
        ...(played_brand ? { played_brand } : {}),
    }
}

export function formatVersionSummary(track, allVersions = [], singerSelected = false) {
    if (!track) return ''
    const info = describeVersion(track, 0, allVersions)
    const parts = []
    if (info.disc) parts.push(info.disc)
    if (info.provider && info.provider !== info.disc) parts.push(info.provider)
    if (parts.length === 0) return ''
    if (singerSelected) parts.push('Singer Selected')
    return parts.join(' • ')
}

export function formatVersionOption(track, idx, allVersions = []) {
    return formatVersionLabel(track, idx, allVersions)
}

async function loadEventSongs(eventId, songbookId) {
    if (!eventId || !songbookId) return []
    const qs = `?event=${encodeURIComponent(eventId)}`
    const snapshot = await fetchCatalogSnapshot(api, `/songbooks/${encodeURIComponent(songbookId)}/public-manifest`, qs)
    const base = snapshot.static_ready && snapshot.manifest_url
        ? await loadStaticCatalog(snapshot.manifest_url)
        : []
    return applyCatalogOverrides(base, snapshot.overrides || [])
}

export function useEventCatalogVersions(currentEvent) {
    const [index, setIndex] = useState(EMPTY_INDEX)
    const [selectedByRequest, setSelectedByRequest] = useState({})
    const eventId = currentEvent?.id || ''
    const songbookId = currentEvent?.public_songbook_id || currentEvent?.songbook_id || ''

    useEffect(() => {
        setSelectedByRequest({})
        setIndex(EMPTY_INDEX)
        if (!eventId || !songbookId) {
            return
        }
        let cancelled = false
        loadEventSongs(eventId, songbookId)
            .then((songs) => {
                if (!cancelled) setIndex(buildCatalogVersionIndex(songs))
            })
            .catch(() => {
                if (!cancelled) setIndex(EMPTY_INDEX)
            })
        return () => { cancelled = true }
    }, [eventId, songbookId])

    const selectVersion = useCallback((requestId, songId) => {
        setSelectedByRequest(prev => ({ ...prev, [requestId]: songId }))
    }, [])

    const resolveForRequest = useCallback((req) => {
        return resolveRequestVersions(req, index, selectedByRequest[req?.id] || '')
    }, [index, selectedByRequest])

    const resolveCompletionStamp = useCallback((req) => {
        const { versions, activeTrack } = resolveRequestVersions(req, index, selectedByRequest[req?.id] || '')
        return extractPlaybackStamp(activeTrack, versions)
    }, [index, selectedByRequest])

    return {
        index,
        selectedByRequest,
        selectVersion,
        resolveForRequest,
        resolveCompletionStamp,
    }
}
