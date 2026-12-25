import { useState, useEffect, useRef, useCallback } from 'preact/hooks'
import { api } from '../../api/client.js'
import { Spinner } from '../../components/Spinner.jsx'
import { showToast, dismissToast, TOAST_KEYS } from '../../components/Toast.jsx'
import { SongRequestModal } from '../../components/SongRequestModal.jsx'
import { SingerQueueModal } from '../../components/SingerQueueModal.jsx'
import { useQueuePolling } from '../../hooks/useQueuePolling.js'
import { useCatalogSearch } from './hooks/useCatalogSearch.js'
import { SingerHeader } from './components/SingerHeader.jsx'
import { CatalogControls } from './components/CatalogControls.jsx'
import { CatalogSongsView } from './components/CatalogSongsView.jsx'
import { CatalogArtistsView } from './components/CatalogArtistsView.jsx'
import { CatalogFavoritesView } from './components/CatalogFavoritesView.jsx'
import { JoinShowModal } from './components/JoinShowModal.jsx'
import { Button } from '../../components/ui/Button.jsx'
import './SingerCatalog.css'
import {
    getFavoriteSongs,
    toggleFavoriteSong,
    getFavoriteArtists,
    toggleFavoriteArtist,
} from '../../utils/favoritesStore.js'
import { releaseScreenWakeLock } from '../../utils/notifications.js'
import { getShowStatusInfo, getStatusTransitionToast } from '../../utils/showStatus.js'
import {
    fetchInitialBookContext,
    formatLoadError,
    hasEventMetadataUpdate,
    mergeEventQueueUpdate,
    QUEUE_STATE_TOAST_KEY,
    resolveActiveQueueStatus,
} from './publicBookHelpers.js'

function playBuzzChime() {
    try {
        const AudioContext = window.AudioContext || window.webkitAudioContext
        if (!AudioContext) return
        const ctx = new AudioContext()
        const now = ctx.currentTime
        const osc = ctx.createOscillator()
        const gain = ctx.createGain()
        osc.type = 'triangle'
        osc.frequency.setValueAtTime(523.25, now)
        osc.frequency.setValueAtTime(659.25, now + 0.12)
        osc.frequency.setValueAtTime(783.99, now + 0.24)
        gain.gain.setValueAtTime(0.2, now)
        gain.gain.exponentialRampToValueAtTime(0.001, now + 0.6)
        osc.connect(gain)
        gain.connect(ctx.destination)
        osc.start(now)
        osc.stop(now + 0.6)
    } catch {}
}

export function PublicBook({ id, code, eventId, eventMode }) {
    const [event, setEvent] = useState(null)
    const [resolvedSongbookId, setResolvedSongbookId] = useState(id || '')
    const [loadingInfo, setLoadingInfo] = useState(true)
    const [infoError, setInfoError] = useState('')
    const [retryCount, setRetryCount] = useState(0)
    const [catalogReloadCount, setCatalogReloadCount] = useState(0)

    const [viewMode, setViewMode] = useState('songs') // 'songs' | 'artists' | 'favorites'
    const [favSongs, setFavSongs] = useState(() => getFavoriteSongs())
    const [favArtists, setFavArtists] = useState(() => getFavoriteArtists())

    const [selectedSongForRequest, setSelectedSongForRequest] = useState(null)
    const [isQueueOpen, setIsQueueOpen] = useState(false)
    const [queueCount, setQueueCount] = useState(0)
    const [myActiveStatus, setMyActiveStatus] = useState(null)

    const [showJoinPrompt, setShowJoinPrompt] = useState(false)
    const [joiningEvent, setJoiningEvent] = useState(false)
    const [joinError, setJoinError] = useState('')

    const buzzedRequestsRef = useRef(new Set())
    const prevEventStatusRef = useRef({ id: null, status: null })
    const lastCatalogRevRef = useRef({ id: null, rev: null })

    // Announce live show status transitions (pause, resume, end, restart) once
    useEffect(() => {
        const currentId = event?.id || null
        const currentStatus = event?.status || null
        const prev = prevEventStatusRef.current
        if (currentId && prev.id === currentId && prev.status && currentStatus && prev.status !== currentStatus) {
            const transition = getStatusTransitionToast(prev.status, currentStatus)
            if (transition) {
                // One show-status toast at a time: "reopened" replaces "ended".
                if (currentStatus === 'ended') dismissToast(QUEUE_STATE_TOAST_KEY)
                showToast(transition.message, transition.type, { key: TOAST_KEYS.showStatus })
            }
        }
        prevEventStatusRef.current = { id: currentId, status: currentStatus }
    }, [event?.id, event?.status])

    // Load initial event and songbook context
    useEffect(() => {
        let cancelled = false
        setLoadingInfo(true)
        setInfoError('')
        setEvent(null)

        const applyContext = (ctx) => {
            if (cancelled) return
            if (ctx.eventData) setEvent(ctx.eventData)
            if (!ctx.songbookId) {
                throw new Error('No songbook specified')
            }
            setResolvedSongbookId(ctx.songbookId)
        }

        const handleContextError = (err) => {
            if (cancelled) return
            setInfoError(formatLoadError(err, code))
        }

        const loadInitialContext = () => {
            try {
                const result = fetchInitialBookContext({ id, code, eventId, eventMode })
                if (typeof result?.then !== 'function') {
                    applyContext(result)
                    if (!cancelled) setLoadingInfo(false)
                    return
                }
                result
                    .then(applyContext)
                    .catch(handleContextError)
                    .finally(() => {
                        if (!cancelled) setLoadingInfo(false)
                    })
            } catch (err) {
                handleContextError(err)
                if (!cancelled) setLoadingInfo(false)
            }
        }

        loadInitialContext()
        return () => { cancelled = true }
    }, [id, code, eventId, eventMode, retryCount])

    // Sync universal favorites across tabs or components
    useEffect(() => {
        const syncFavorites = () => {
            setFavSongs(getFavoriteSongs())
            setFavArtists(getFavoriteArtists())
        }
        window.addEventListener('micup_favorites_changed', syncFavorites)
        return () => window.removeEventListener('micup_favorites_changed', syncFavorites)
    }, [])

    const handleJoinShow = async (cleanCode) => {
        setJoiningEvent(true)
        setJoinError('')
        try {
            const eventData = await api.get(`/join/${encodeURIComponent(cleanCode)}`)
            if (!eventData || !eventData.id) {
                setJoinError(`Show "${cleanCode}" not found or has ended`)
                return
            }
            setEvent(eventData)
            if (eventData.public_songbook_id || eventData.songbook_id) {
                setResolvedSongbookId(eventData.public_songbook_id || eventData.songbook_id)
            }
            setShowJoinPrompt(false)
            showToast(getShowStatusInfo(eventData).joinToast(eventData.name))
        } catch {
            setJoinError(`Show code "${cleanCode}" not found. Ask your KJ for tonight's code.`)
        } finally {
            setJoiningEvent(false)
        }
    }

    // Queue polling and stage alert management
    const queueEndpoint = event?.id ? `/events/${event.id}/queue` : null

    const handleQueueData = useCallback((data) => {
        if (!data) return
        const q = data.queue || []
        setQueueCount(q.length)

        if (event && hasEventMetadataUpdate(data)) {
            if (data.songbook_id && data.songbook_id !== event.songbook_id) {
                setResolvedSongbookId(data.songbook_id)
            }
            setEvent(prev => mergeEventQueueUpdate(prev, data))
        }
        if (event?.id && data.catalog_revision) {
            const prevRev = lastCatalogRevRef.current
            if (prevRev.id === event.id && prevRev.rev && prevRev.rev !== data.catalog_revision) {
                setCatalogReloadCount(c => c + 1)
            }
            lastCatalogRevRef.current = { id: event.id, rev: data.catalog_revision }
        }

        const targetKey = event?.id
        if (!targetKey) return
        const effectiveStatus = data.event_status || event?.status
        if (effectiveStatus === 'ended') {
            releaseScreenWakeLock()
            setMyActiveStatus(null)
            return
        }

        const nextStatus = resolveActiveQueueStatus(q, targetKey, buzzedRequestsRef.current, playBuzzChime)
        if (!nextStatus) {
            releaseScreenWakeLock()
        }
        setMyActiveStatus(nextStatus)
    }, [event?.id, event?.status, event?.songbook_id])

    useQueuePolling({
        endpoint: queueEndpoint,
        enabled: !!queueEndpoint,
        interval: 6000,
        stopOn404: true,
        useSince: false,
        onData: handleQueueData,
    })

    const {
        allSongs,
        catalogName,
        totalSongs,
        loadingSongs,
        query,
        setQuery,
        indexing,
        activeLetter,
        setActiveLetter,
        activeArtistLetter,
        setActiveArtistLetter,
        activeArtistFilter,
        setActiveArtistFilter,
        expandedArtists,
        loadingArtistSongs,
        catalogError,
        toggleArtistExpand,
        expandAllArtists,
        collapseAllArtists,
        isSearching,
        displaySongs,
        artistGroups,
        letterCounts,
        artistLetterCounts,
        uniqueArtistsCount,
        tonightFavoriteSongs,
        catalogFavoriteArtists,
        displayedFavoriteArtists,
        displayedTonightSongs,
        displayedOffBookSongs,
        displayedOffBookArtists,
        totalTonightFavoritesCount,
        isRepertoireEmpty,
    } = useCatalogSearch({
        resolvedSongbookId,
        eventCode: event?.id ? '' : code,
        eventId: event?.id || eventId,
        favSongs,
        favArtists,
        viewMode,
        retryCount: retryCount + catalogReloadCount,
    })

    const handleToggleSongFavorite = (e, song) => {
        e.stopPropagation()
        const next = toggleFavoriteSong(song)
        const title = song.title || song.label || ''
        showToast(next ? `★ Added "${title}" to your Favorites!` : `Removed "${title}" from Favorites`)
    }

    const handleToggleArtistFavorite = (e, artistName) => {
        e.stopPropagation()
        const next = toggleFavoriteArtist(artistName)
        showToast(next ? `★ Added ${artistName} to favorite artists!` : `Removed ${artistName} from favorites`)
    }

    if (loadingInfo) {
        return <Spinner label="Loading catalog..." />
    }

    const displayError = infoError || catalogError
    if (displayError) {
        return (
            <div class="public-book-error">
                <p class="public-book-error__msg">{displayError}</p>
                <div class="public-book-error__actions">
                    <Button type="button" onClick={() => { setInfoError(''); setResolvedSongbookId(id || ''); setRetryCount(c => c + 1) }} variant="primary" size="sm">
                        Try Again
                    </Button>
                    <Button href="/" variant="secondary" size="sm">Return Home</Button>
                </div>
            </div>
        )
    }

    return (
        <div class="public-book-shell">
            <SingerHeader
                event={event}
                songbook={{ name: catalogName }}
                totalSongs={totalSongs}
                uniqueArtistsCount={uniqueArtistsCount}
                totalFavoritesCount={totalTonightFavoritesCount}
                viewMode={viewMode}
                setViewMode={setViewMode}
                code={code}
                myActiveStatus={myActiveStatus}
                queueCount={queueCount}
                onOpenQueue={() => setIsQueueOpen(true)}
                onOpenJoinPrompt={() => setShowJoinPrompt(true)}
            />

            <CatalogControls
                viewMode={viewMode}
                query={query}
                onQueryChange={setQuery}
                onClearQuery={() => setQuery('')}
                isSearching={isSearching}
                catalogFavoriteArtists={catalogFavoriteArtists}
                activeArtistFilter={activeArtistFilter}
                onSelectArtistFilter={setActiveArtistFilter}
                activeLetter={activeLetter}
                letterCounts={letterCounts}
                onSelectLetter={setActiveLetter}
                activeArtistLetter={activeArtistLetter}
                artistLetterCounts={artistLetterCounts}
                onSelectArtistLetter={setActiveArtistLetter}
                displaySongsCount={displaySongs.length}
                totalSongs={totalSongs}
                artistGroupsCount={artistGroups.length}
                uniqueArtistsCount={uniqueArtistsCount}
                tonightFavoriteSongsCount={tonightFavoriteSongs.length}
                displayedTonightSongsCount={displayedTonightSongs.length}
                displayedFavoriteArtistsCount={displayedFavoriteArtists.length}
                onExpandAllArtists={() => expandAllArtists(artistGroups)}
                onCollapseAllArtists={collapseAllArtists}
            />

            {loadingSongs ? (
                <Spinner label="Loading catalog..." />
            ) : indexing && !allSongs.length ? (
                <Spinner label="Building search index..." />
            ) : viewMode === 'songs' ? (
                <CatalogSongsView
                    displaySongs={displaySongs}
                    query={query}
                    isSearching={isSearching}
                    event={event}
                    onSelectSong={(song) => setSelectedSongForRequest(song)}
                    onToggleFavorite={handleToggleSongFavorite}
                    onRequestWriteIn={(initialTitle) => setSelectedSongForRequest({ is_write_in: true, title: initialTitle || '', artist: '' })}
                />
            ) : viewMode === 'artists' ? (
                <CatalogArtistsView
                    artistGroups={artistGroups}
                    query={query}
                    expandedArtists={expandedArtists}
                    loadingArtistSongs={loadingArtistSongs}
                    event={event}
                    onToggleArtistExpand={toggleArtistExpand}
                    onToggleArtistFavorite={handleToggleArtistFavorite}
                    onToggleSongFavorite={handleToggleSongFavorite}
                    onSelectSong={(song) => setSelectedSongForRequest(song)}
                />
            ) : (
                <CatalogFavoritesView
                    isRepertoireEmpty={isRepertoireEmpty}
                    isSearching={isSearching}
                    query={query}
                    displayedFavoriteArtists={displayedFavoriteArtists}
                    displayedTonightSongs={displayedTonightSongs}
                    displayedOffBookSongs={displayedOffBookSongs}
                    displayedOffBookArtists={displayedOffBookArtists}
                    expandedArtists={expandedArtists}
                    loadingArtistSongs={loadingArtistSongs}
                    event={event}
                    onToggleArtistExpand={toggleArtistExpand}
                    onToggleArtistFavorite={handleToggleArtistFavorite}
                    onToggleSongFavorite={handleToggleSongFavorite}
                    onSelectSong={(song) => setSelectedSongForRequest(song)}
                    onSwitchToSongs={() => setViewMode('songs')}
                />
            )}

            <SongRequestModal 
                song={selectedSongForRequest}
                songbookId={resolvedSongbookId}
                eventId={event?.id}
                eventStatus={event?.status}
                eventDelay={event?.submission_delay}
                eventRotationMode={event?.rotation_mode}
                allowKeyChange={event ? (event.allow_key_change !== false) : true}
                isOpen={!!selectedSongForRequest}
                onClose={() => setSelectedSongForRequest(null)}
                onEventJoined={(joinedEvent) => setEvent(joinedEvent)}
                onEventStatusChange={(nextStatus) => setEvent(prev => prev ? { ...prev, status: nextStatus } : prev)}
                onRequestSubmitted={() => {
                    setIsQueueOpen(true)
                }}
            />

            <SingerQueueModal 
                songbookId={resolvedSongbookId}
                songbookName={catalogName || event?.name}
                eventId={event?.id}
                eventName={event?.name}
                eventStatus={event?.status}
                venueName={event?.venue_name}
                rotationMode={event?.rotation_mode}
                autoAccept={event?.auto_accept}
                allowSongReplacement={!!event?.allow_song_replacement}
                allowKeyChange={event?.allow_key_change !== false}
                allowWriteIns={!!event?.allow_write_ins}
                isOpen={isQueueOpen}
                onClose={() => setIsQueueOpen(false)}
                onEventJoined={(joinedEvent) => setEvent(joinedEvent)}
                onEventStatusChange={(nextStatus) => setEvent(prev => prev ? { ...prev, status: nextStatus } : prev)}
                onReRequest={(song) => {
                    const statusInfo = getShowStatusInfo(event)
                    if (statusInfo.isPaused || statusInfo.isEnded) {
                        showToast(statusInfo.requestBlockedMessage, 'info')
                        return
                    }
                    setIsQueueOpen(false)
                    setSelectedSongForRequest(song)
                }}
            />

            <JoinShowModal
                isOpen={showJoinPrompt}
                onClose={() => setShowJoinPrompt(false)}
                onJoin={handleJoinShow}
                joining={joiningEvent}
                joinError={joinError}
            />
        </div>
    )
}
