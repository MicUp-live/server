import { useState, useEffect, useRef, useMemo, useCallback } from 'preact/hooks'
import { api } from '../api/client.js'
import { Spinner } from '../components/Spinner.jsx'
import { showToast } from '../components/toastState.js'
import { useQueuePolling } from '../hooks/useQueuePolling.js'
import { getShowStatusInfo } from '../utils/showStatus.js'
import { mergeEventQueueUpdate } from './singer/publicBookHelpers.js'
import { useKioskSession } from './kiosk/hooks/useKioskSession.js'
import { fetchKioskEvent, resolveKioskCatalog, initKioskSearchWorker } from './kiosk/utils/kioskCatalogLoader.js'
import { KioskHeader } from './kiosk/components/KioskHeader.jsx'
import { KioskCatalogView } from './kiosk/components/KioskCatalogView.jsx'
import { KioskRequestModal } from './kiosk/components/KioskRequestModal.jsx'
import { KioskExitModal } from './kiosk/components/KioskExitModal.jsx'
import { KioskSuccessSplash } from './kiosk/components/KioskSuccessSplash.jsx'
import { Button } from '../components/ui/Button.jsx'
import { Icon } from '../components/ui/Icon.jsx'
import './kiosk/Kiosk.css'

import {
    getLetterBucket,
    firstAvailableLetterFromCounts,
    countSongsByLetter,
    groupSongsByArtist,
} from './singer/utils/overlayCatalog.js'

export function Kiosk({ id, code }) {
    const [event, setEvent] = useState(null)
    const [catalogTotal, setCatalogTotal] = useState(0)
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState('')

    // Catalog state
    const [staticManifest, setStaticManifest] = useState(null)
    const [allSongs, setAllSongs] = useState([])
    const [workerArtists, setWorkerArtists] = useState([])
    const [workerLetterCounts, setWorkerLetterCounts] = useState(null)
    const [workerReady, setWorkerReady] = useState(false)
    const [expandedArtistSongs, setExpandedArtistSongs] = useState({})
    const [expandedArtists, setExpandedArtists] = useState(new Set())
    const [loadingArtistSongs, setLoadingArtistSongs] = useState({})

    // View / browse state
    const [viewMode, setViewMode] = useState('songs') // 'songs' | 'artists'
    const [activeLetter, setActiveLetter] = useState('A')
    const [activeArtistLetter, setActiveArtistLetter] = useState('A')

    // Search state
    const [query, setQuery] = useState('')
    const [searchResults, setSearchResults] = useState([])
    const [artistSearchResults, setArtistSearchResults] = useState([])
    const [indexing, setIndexing] = useState(false)
    const workerRef = useRef(null)
    const initialShardRef = useRef(null)
    const activeLetterRef = useRef(activeLetter)
    activeLetterRef.current = activeLetter
    const songListRef = useRef(null)
    const artistListRef = useRef(null)

    const {
        selectedSong,
        setSelectedSong,
        singerName,
        setSingerName,
        keyChange,
        setKeyChange,
        notes,
        setNotes,
        submitting,
        successSinger,
        countdown,
        showExitModal,
        setShowExitModal,
        pinInput,
        setPinInput,
        pinError,
        verifyingPin,
        handleResetKiosk,
        handleSubmitRequest,
        handleExitKiosk,
    } = useKioskSession({
        event,
        query,
        setQuery,
        setSearchResults,
        setArtistSearchResults,
        onEventStatusChange: (nextStatus) => setEvent(prev => prev ? { ...prev, status: nextStatus } : prev),
    })

    const [catalogReloadCount, setCatalogReloadCount] = useState(0)
    const lastCatalogRevRef = useRef({ id: null, rev: null })

    useEffect(() => () => { workerRef.current?.terminate(); workerRef.current = null }, [])

    useQueuePolling({
        endpoint: event?.id ? `/events/${event.id}/queue` : null,
        enabled: !!event?.id,
        interval: 6000,
        stopOn404: true,
        useSince: false,
        onData: (data) => {
            if (!data) return
            setEvent(prev => mergeEventQueueUpdate(prev, data))
            if (event?.id && data.catalog_revision) {
                const prevRev = lastCatalogRevRef.current
                if (prevRev.id === event.id && prevRev.rev && prevRev.rev !== data.catalog_revision) {
                    setCatalogReloadCount(c => c + 1)
                }
                lastCatalogRevRef.current = { id: event.id, rev: data.catalog_revision }
            }
        },
    })

    const handleSelectSong = useCallback((song) => {
        const statusInfo = getShowStatusInfo(event)
        if (statusInfo.isPaused || statusInfo.isEnded) {
            showToast(statusInfo.requestBlockedMessage, 'info')
            return
        }
        setSelectedSong(song)
    }, [event, setSelectedSong])

    // Load Event metadata
    useEffect(() => {
        let cancelled = false
        setLoading(true)
        setError('')
        setEvent(null)

        const loadEvent = async () => {
            try {
                const ev = await fetchKioskEvent(api, { id, code })
                if (!cancelled) {
                    setEvent(ev)
                    if (!ev?.id || (!ev?.songbook_id && !ev?.public_songbook_id)) {
                        setLoading(false)
                    }
                }
            } catch (err) {
                if (!cancelled) {
                    setError(err.message || 'Failed to load kiosk catalog')
                    setLoading(false)
                }
            }
        }

        void loadEvent()
        return () => { cancelled = true }
    }, [id, code])

    // Load full catalog manifest + first letter shard whenever event or songbook changes
    useEffect(() => {
        if (!event?.id || (!event?.songbook_id && !event?.public_songbook_id)) return
        let cancelled = false
        if (catalogReloadCount === 0) setLoading(true)
        setStaticManifest(null)
        setAllSongs([])
        setWorkerArtists([])
        setWorkerLetterCounts(null)
        setWorkerReady(false)
        setExpandedArtistSongs({})
        setExpandedArtists(new Set())
        workerRef.current?.terminate()
        workerRef.current = null

        const loadCatalog = async () => {
            try {
                const result = await resolveKioskCatalog(api, event)
                if (cancelled) return

                if (result.mode === 'overlay') {
                    const { overlay } = result
                    setAllSongs(overlay.songs)
                    setCatalogTotal(overlay.totalSongs)
                    setActiveLetter(overlay.firstLetter || 'A')
                    if (overlay.firstArtistLetter) setActiveArtistLetter(overlay.firstArtistLetter)
                    return
                }

                const { initial } = result
                initialShardRef.current = { manifest: initial.manifest, letter: initial.resolvedLetter }
                setStaticManifest(initial.manifest)
                setAllSongs(initial.songs)
                setCatalogTotal(initial.total)
                setActiveLetter(initial.resolvedLetter)
                setIndexing(true)
                initKioskSearchWorker({
                    workerRef,
                    baseDir: initial.baseDir,
                    searchPath: initial.manifest.search_path,
                    overrides: initial.overrides,
                    isCancelled: () => cancelled,
                    onReady: ({ artists, total, letterCounts, initialLetter, initialSongs }) => {
                        setWorkerArtists(artists || [])
                        setWorkerLetterCounts(letterCounts)
                        setCatalogTotal(total)
                        const preferred = activeLetterRef.current || initial.resolvedLetter
                        const resolvedLetter = letterCounts[preferred] ? preferred : (initialLetter || firstAvailableLetterFromCounts(letterCounts))
                        if (resolvedLetter === initialLetter) {
                            initialShardRef.current = { manifest: initial.manifest, letter: resolvedLetter }
                            setAllSongs(initialSongs || [])
                        } else {
                            initialShardRef.current = null
                        }
                        setActiveLetter(resolvedLetter)
                        setWorkerReady(true)
                    },
                    onError: () => setError('Failed to load catalog. Please try again.'),
                    onDone: () => setIndexing(false),
                })
            } catch (err) {
                if (!cancelled) setError(err.message || 'Failed to load kiosk catalog')
            } finally {
                if (!cancelled) setLoading(false)
            }
        }

        void loadCatalog()
        return () => { cancelled = true }
    }, [event?.id, event?.songbook_id, catalogReloadCount])

    // Load letter songs from the search worker when letter changes in songs view
    useEffect(() => {
        if (!staticManifest || !activeLetter || !workerReady || !workerRef.current) return
        const initial = initialShardRef.current
        initialShardRef.current = null
        if (initial?.manifest === staticManifest && initial.letter === activeLetter) return
        let cancelled = false
        workerRef.current.getLetterSongs(activeLetter)
            .then(res => { if (!cancelled) setAllSongs(res.songs || []) })
            .catch(() => { if (!cancelled) showToast('Failed to load catalog page', 'error') })
        return () => { cancelled = true }
    }, [staticManifest, activeLetter, workerReady])

    // Search
    useEffect(() => {
        if (!query.trim()) {
            setSearchResults([])
            setArtistSearchResults([])
            return
        }
        let cancelled = false
        if (viewMode === 'artists' && workerRef.current) {
            workerRef.current.searchArtists(query.trim())
                .then(res => { if (!cancelled) setArtistSearchResults(res.results || []) })
                .catch(console.error)
        } else {
            const fallback = (allSongs || []).filter(s =>
                [s.title, s.label, s.artist].some(v => (v || '').toLowerCase().includes(query.toLowerCase().trim()))
            )
            const search = workerRef.current?.search(query.trim()) || Promise.resolve({ results: fallback })
            search
                .then(res => { if (!cancelled) setSearchResults(res.results || []) })
                .catch(() => { if (!cancelled) setSearchResults(fallback) })
        }
        return () => { cancelled = true }
    }, [query, workerReady, viewMode, allSongs])

    // Computed letter counts
    const letterCounts = useMemo(() => workerLetterCounts || (staticManifest
        ? Object.fromEntries(Object.entries(staticManifest.letters || {}).map(([l, v]) => [l, v.count]))
        : countSongsByLetter(allSongs))
    , [staticManifest, allSongs, workerLetterCounts])

    const artistLetterCounts = useMemo(() => {
        const counts = {}
        const source = workerArtists.length > 0
            ? workerArtists
            : Array.from(new Set(allSongs.map(s => (s.artist || '').trim()))).map(a => ({ artist: a }))
        for (const a of source) {
            const bucket = getLetterBucket(a.artist)
            counts[bucket] = (counts[bucket] || 0) + 1
        }
        return counts
    }, [workerArtists, allSongs])

    const uniqueArtistsCount = useMemo(() => {
        if (staticManifest && workerReady) return workerArtists.length
        if (staticManifest && indexing) return null
        return new Set(allSongs.map(s => (s.artist || '').trim().toLowerCase()).filter(Boolean)).size
    }, [staticManifest, workerReady, indexing, workerArtists, allSongs])

    const isSearching = query.trim().length > 0

    const artistGroups = useMemo(() => {
        if (workerArtists.length > 0) {
            const list = isSearching ? artistSearchResults
                : workerArtists.filter(a => getLetterBucket(a.artist) === activeArtistLetter)
            return list.map(item => ({
                artist: item.artist,
                norm: item.norm,
                count: item.count,
                songs: expandedArtistSongs[item.norm] || [],
            })).sort((a, b) => a.artist.localeCompare(b.artist, undefined, { sensitivity: 'base' }))
        }
        return groupSongsByArtist(isSearching ? searchResults : allSongs, { activeArtistLetter, isSearching })
    }, [workerArtists, artistSearchResults, allSongs, searchResults, isSearching, activeArtistLetter, expandedArtistSongs])

    const displaySongs = isSearching ? searchResults : (staticManifest ? allSongs : allSongs.filter(s => getLetterBucket(s.title || s.label) === activeLetter))

    const handleJumpToLetter = useCallback((letter) => {
        if (isSearching) return
        setActiveLetter(letter)
        songListRef.current?.scrollTo({ top: 0 })
    }, [isSearching])

    const handleSelectArtistLetter = useCallback((letter) => {
        if (isSearching) return
        setActiveArtistLetter(letter)
        artistListRef.current?.scrollTo({ top: 0 })
    }, [isSearching])

    const toggleArtistExpand = (norm) => {
        setExpandedArtists(prev => {
            const next = new Set(prev)
            const willExpand = !next.has(norm)
            if (willExpand) {
                next.add(norm)
                if (workerRef.current && !expandedArtistSongs[norm]) {
                    setLoadingArtistSongs(s => ({ ...s, [norm]: true }))
                    workerRef.current.getArtistSongs(norm)
                        .then(res => setExpandedArtistSongs(s => ({ ...s, [norm]: res.songs || [] })))
                        .catch(console.error)
                        .finally(() => setLoadingArtistSongs(s => ({ ...s, [norm]: false })))
                }
            } else {
                next.delete(norm)
            }
            return next
        })
    }

    if (loading) {
        return (
            <div class="kiosk-state-screen">
                <Spinner size="lg" label="Initializing Kiosk..." />
            </div>
        )
    }

    if (error) {
        return (
            <div class="kiosk-state-screen">
                <h2>Kiosk Offline</h2>
                <p class="kiosk-state-screen__msg">{error}</p>
                <Button variant="secondary" onClick={() => window.location.reload()}>Retry</Button>
            </div>
        )
    }

    if (successSinger) {
        return (
            <KioskSuccessSplash
                successSinger={successSinger}
                countdown={countdown}
                onReset={handleResetKiosk}
            />
        )
    }

    return (
        <div class="kiosk-shell">
            <KioskHeader
                event={event}
                onOpenExitModal={() => {
                    setShowExitModal(true)
                    setPinInput('')
                }}
            />

            <div class="kiosk-search-bar">
                <div class="kiosk-search-box">
                    <Icon name="search" size={18} class="kiosk-search-icon" />
                    <input
                        type="text"
                        class="kiosk-search-input"
                        placeholder="Search by Song Title or Artist..."
                        value={query}
                        onInput={(e) => setQuery(e.currentTarget.value)}
                    />
                    {query && (
                        <button
                            type="button"
                            class="kiosk-search-clear"
                            onClick={() => setQuery('')}
                            aria-label="Clear search"
                        >
                            <Icon name="x" size={16} />
                        </button>
                    )}
                </div>
            </div>

            <KioskCatalogView
                eventStatus={event?.status}
                viewMode={viewMode}
                onSelectViewMode={setViewMode}
                catalogTotal={catalogTotal}
                uniqueArtistsCount={uniqueArtistsCount}
                indexing={indexing}
                loadingSongs={Boolean(staticManifest && indexing && allSongs.length === 0)}
                activeLetter={activeLetter}
                letterCounts={letterCounts}
                onSelectLetter={handleJumpToLetter}
                activeArtistLetter={activeArtistLetter}
                artistLetterCounts={artistLetterCounts}
                onSelectArtistLetter={handleSelectArtistLetter}
                isSearching={isSearching}
                displaySongs={displaySongs}
                artistGroups={artistGroups}
                expandedArtists={expandedArtists}
                expandedArtistSongs={expandedArtistSongs}
                loadingArtistSongs={loadingArtistSongs}
                query={query}
                onClearQuery={() => setQuery('')}
                onSelectSong={handleSelectSong}
                onToggleArtistExpand={toggleArtistExpand}
                songListRef={songListRef}
                artistListRef={artistListRef}
            />

            <KioskRequestModal
                song={selectedSong}
                event={event}
                singerName={singerName}
                onSingerNameChange={setSingerName}
                keyChange={keyChange}
                onKeyChange={setKeyChange}
                notes={notes}
                onNotesChange={setNotes}
                submitting={submitting}
                onSubmit={handleSubmitRequest}
                onClose={() => setSelectedSong(null)}
            />

            <KioskExitModal
                isOpen={showExitModal}
                pinInput={pinInput}
                onPinInputChange={setPinInput}
                pinError={pinError}
                verifyingPin={verifyingPin}
                onVerifyPin={handleExitKiosk}
                onClose={() => setShowExitModal(false)}
            />
        </div>
    )
}
