import { countLabel } from '../../../utils/plural.js'
import { useState, useRef, useMemo, useEffect } from 'preact/hooks'
import { useVirtualizer } from '@tanstack/react-virtual'
import { api } from '../../../api/client.js'
import { ErrorBanner } from '../../../components/Banner.jsx'
import { Spinner } from '../../../components/Spinner.jsx'
import { showToast } from '../../../components/Toast.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import './QueueDialogs.css'
import { fetchAllSongsForSongbook, generateSongbookCSV, downloadCSV } from '../../../utils/songbookExport.js'
import { formatImportJobSummary } from '../../../components/developerKeyPresets.js'
import { EditSongModal } from './EditSongModal.jsx'

export function SongManagerView({ songbook, onClose, onSongsChanged, onSyncHoster }) {
    const [songs, setSongs] = useState([])
    const [latestJob, setLatestJob] = useState(null)
    const [songsLoading, setSongsLoading] = useState(false)
    const [songForm, setSongForm] = useState({ artist: '', title: '', disc: '', source: '', genre: '', video_url: '' })
    const [songFilter, setSongFilter] = useState('')
    const [visibilityFilter, setVisibilityFilter] = useState('all')
    const [editingSong, setEditingSong] = useState(null)
    const [selectedSongIds, setSelectedSongIds] = useState(new Set())
    const [isDeletingBatch, setIsDeletingBatch] = useState(false)
    const [exportingId, setExportingId] = useState(null)
    const [error, setError] = useState('')
    const [addSongOpen, setAddSongOpen] = useState(false)
    const initialLoadDone = useRef(false)

    const songLoadSequence = useRef(0)
    const editSongSeq = useRef(0)
    const parentRef = useRef(null)

    const openEditSong = (song) => {
        const seq = ++editSongSeq.current
        const initialLocation = song.location || ''
        setEditingSong({
            song_id: song.song_id,
            artist: song.artist || '',
            title: song.title || '',
            disc: song.disc || '',
            source: song.source || '',
            genre: song.genre || '',
            video_url: song.video_url || '',
            is_available: song.is_available !== false,
            location: initialLocation,
            locationLoading: !initialLocation && Boolean(songbook?.id && song.song_id),
            locationError: false,
        })
        if (!initialLocation && songbook?.id && song.song_id) {
            api.get(`/songbooks/${songbook.id}/songs/${song.song_id}`)
                .then((detail) => {
                    if (seq !== editSongSeq.current) return
                    setEditingSong((prev) => prev && prev.song_id === song.song_id
                        ? { ...prev, location: detail?.location || '', locationLoading: false, locationError: false }
                        : prev)
                })
                .catch(() => {
                    if (seq !== editSongSeq.current) return
                    setEditingSong((prev) => prev && prev.song_id === song.song_id
                        ? { ...prev, locationLoading: false, locationError: true }
                        : prev)
                })
        }
    }

    const loadSongs = async (targetSongbook) => {
        const sequence = ++songLoadSequence.current
        setSongsLoading(true)
        try {
            const all = await fetchAllSongsForSongbook(targetSongbook)
            if (sequence === songLoadSequence.current) {
                setSongs(all)
                setSelectedSongIds(new Set())
                if (!initialLoadDone.current) {
                    initialLoadDone.current = true
                    if (all.length === 0) setAddSongOpen(true)
                }
            }
        } catch (err) {
            if (sequence === songLoadSequence.current) setError(err.message || 'Failed to load songs')
        } finally {
            if (sequence === songLoadSequence.current) setSongsLoading(false)
        }
    }

    useEffect(() => {
        let cancelled = false
        initialLoadDone.current = false
        setSongs([])
        setLatestJob(null)
        setVisibilityFilter('all')
        setSelectedSongIds(new Set())
        editSongSeq.current += 1
        setEditingSong(null)
        if (songbook) {
            void loadSongs(songbook)
            api.get(`/songbooks/${songbook.id}/import-jobs/latest`)
                .then((job) => { if (!cancelled) setLatestJob(job || null) })
                .catch(() => { if (!cancelled) setLatestJob(null) })
        }
        return () => {
            cancelled = true
            songLoadSequence.current += 1
            editSongSeq.current += 1
        }
    }, [songbook?.id])

    const exportCSV = async (targetSongbook, existingSongs = null) => {
        if (exportingId) return
        try {
            setExportingId(targetSongbook.id)
            let songList = existingSongs
            if (!songList) {
                showToast('Preparing full CSV export...')
                songList = await fetchAllSongsForSongbook(targetSongbook)
            }
            if (!songList || songList.length === 0) {
                showToast('No songs to export in this songbook', 'error')
                return
            }
            const csvContent = generateSongbookCSV(songList)
            const safeName = (targetSongbook.name || 'songbook').replace(/[^a-zA-Z0-9_-]/g, '_')
            downloadCSV(csvContent, `${safeName}_catalog.csv`)
            showToast(`Exported ${countLabel(songList.length, 'song')} to CSV`)
        } catch (err) {
            console.error('Failed to export CSV:', err)
            showToast('Failed to export CSV', 'error')
        } finally {
            setExportingId(null)
        }
    }

    const addSong = async (event) => {
        event.preventDefault()
        if (!songForm.artist.trim() || !songForm.title.trim()) return
        try {
            await api.post(`/songbooks/${songbook.id}/songs`, {
                artist: songForm.artist.trim(),
                title: songForm.title.trim(),
                disc: songForm.disc.trim(),
                source: songForm.source.trim(),
                genre: songForm.genre.trim(),
                video_url: songForm.video_url.trim(),
            })
            setSongForm({ artist: '', title: '', disc: '', source: '', genre: '', video_url: '' })
            await loadSongs(songbook)
            onSongsChanged?.()
            showToast('Song added to catalog')
        } catch (err) {
            setError(err.message || 'Failed to add song')
        }
    }

    const saveEditedSong = async (event) => {
        event.preventDefault()
        if (!editingSong || !editingSong.artist.trim() || !editingSong.title.trim()) return
        try {
            await api.patch(`/songbooks/${songbook.id}/songs/${editingSong.song_id}`, {
                artist: editingSong.artist.trim(),
                title: editingSong.title.trim(),
                disc: editingSong.disc?.trim() || '',
                source: editingSong.source?.trim() || '',
                genre: editingSong.genre?.trim() || '',
                video_url: editingSong.video_url?.trim() || '',
                is_available: editingSong.is_available !== false,
            })
            setEditingSong(null)
            await loadSongs(songbook)
            onSongsChanged?.()
            showToast('Song updated')
        } catch (err) {
            setError(err.message || 'Failed to update song')
            if (err.status === 404 || err.status === 409) {
                setEditingSong(null)
                await loadSongs(songbook)
            }
        }
    }

    const toggleSongVisibility = async (song) => {
        const nextVisible = song.is_available === false
        try {
            await api.patch(`/songbooks/${songbook.id}/songs/${song.song_id}`, {
                is_available: nextVisible,
            })
            await loadSongs(songbook)
            onSongsChanged?.()
            showToast(nextVisible ? 'Song shown to singers' : 'Song hidden from singers')
        } catch (err) {
            setError(err.message || 'Failed to update song visibility')
            if (err.status === 404 || err.status === 409) await loadSongs(songbook)
        }
    }

    const deleteSong = async (song) => {
        if (!confirm(`Delete "${song.label || song.title}"?`)) return
        try {
            await api.delete(`/songbooks/${songbook.id}/songs/${song.song_id}`)
            await loadSongs(songbook)
            onSongsChanged?.()
            showToast('Song deleted')
        } catch (err) {
            setError(err.message || 'Failed to delete song')
            if (err.status === 404 || err.status === 409) await loadSongs(songbook)
        }
    }

    const toggleSelectSong = (songId) => {
        setSelectedSongIds(prev => {
            const next = new Set(prev)
            if (next.has(songId)) next.delete(songId)
            else next.add(songId)
            return next
        })
    }

    const toggleSelectAll = (filteredList) => {
        if (selectedSongIds.size === filteredList.length) {
            setSelectedSongIds(new Set())
        } else {
            setSelectedSongIds(new Set(filteredList.map(s => s.song_id)))
        }
    }

    const handleBatchDelete = async () => {
        const count = selectedSongIds.size
        if (count === 0) return
        if (!confirm(`Are you sure you want to delete ${count} selected songs?`)) return

        setIsDeletingBatch(true)
        try {
            const result = await api.post(`/songbooks/${songbook.id}/songs/batch-delete`, {
                song_ids: Array.from(selectedSongIds),
            })
            showToast(`Deleted ${countLabel(result.deleted, 'song')}`)
            setSelectedSongIds(new Set())
            await loadSongs(songbook)
            onSongsChanged?.()
        } catch (err) {
            const deleted = err.data?.deleted || 0
            const message = err.message || 'Failed to delete selected songs'
            showToast(deleted ? `Deleted ${countLabel(deleted, 'song')}. ${message}` : message, 'error')
            if (deleted || err.status === 409) {
                await loadSongs(songbook)
                onSongsChanged?.()
            }
        } finally {
            setIsDeletingBatch(false)
        }
    }

    const handleClearAllSongs = async () => {
        if (songs.length === 0) return
        const promptText = prompt(`WARNING: This will permanently delete ALL ${songs.length} songs in "${songbook.name}".\n\nType "CLEAR" to confirm:`)
        if (promptText !== 'CLEAR') {
            showToast('Clear cancelled')
            return
        }

        setIsDeletingBatch(true)
        try {
            await api.post(`/songbooks/${songbook.id}/songs/clear`)
            showToast(`Cleared all songs in "${songbook.name}"`)
            setSelectedSongIds(new Set())
            await loadSongs(songbook)
            onSongsChanged?.()
        } catch (err) {
            showToast(err.message || 'Failed to clear songs', 'error')
        } finally {
            setIsDeletingBatch(false)
        }
    }

    const hiddenCount = useMemo(
        () => songs.filter(s => s.is_available === false).length,
        [songs]
    )

    useEffect(() => {
        if (hiddenCount === 0 && visibilityFilter !== 'all') {
            setVisibilityFilter('all')
        }
    }, [hiddenCount, visibilityFilter])

    const filteredSongs = useMemo(() => {
        const byVisibility = visibilityFilter === 'hidden'
            ? songs.filter(s => s.is_available === false)
            : visibilityFilter === 'visible'
                ? songs.filter(s => s.is_available !== false)
                : songs
        if (!songFilter.trim()) return byVisibility
        const q = songFilter.toLowerCase()
        return byVisibility.filter(s =>
            (s.artist || '').toLowerCase().includes(q) ||
            (s.title || '').toLowerCase().includes(q) ||
            (s.label || '').toLowerCase().includes(q) ||
            (s.disc || '').toLowerCase().includes(q) ||
            (s.source || '').toLowerCase().includes(q) ||
            (s.genre || '').toLowerCase().includes(q)
        )
    }, [songs, songFilter, visibilityFilter])

    const rowVirtualizer = useVirtualizer({
        count: filteredSongs.length,
        getScrollElement: () => parentRef.current,
        estimateSize: () => 88,
        overscan: 10,
    })

    const isAllSelected = filteredSongs.length > 0 && selectedSongIds.size === filteredSongs.length
    const latestSync = formatImportJobSummary(latestJob)

    return (
        <div class="container kj-song-manager-shell">
            <div class="kj-sm-topbar">
                <Button type="button" variant="secondary" size="sm" onClick={onClose}>← Back</Button>
                <div class="kj-sm-topbar-actions">
                    <span class="kj-sm-count">
                        {songs.length} {songs.length === 1 ? 'song' : 'songs'}
                    </span>
                    {onSyncHoster && (
                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            onClick={onSyncHoster}
                            title="Sync this songbook with MicUp Hoster desktop"
                        >
                            <Icon name="refresh" size={14} />
                            Sync via MicUp Hoster
                        </Button>
                    )}
                    <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={() => exportCSV(songbook, songs)}
                        disabled={songs.length === 0 || exportingId === songbook.id}
                        title="Download complete catalog as CSV"
                    >
                        <Icon name={exportingId === songbook.id ? 'clock' : 'download'} size={14} />
                        {exportingId === songbook.id ? 'Exporting...' : 'Export CSV'}
                    </Button>
                    <Button
                        type="button"
                        variant="danger"
                        size="sm"
                        onClick={handleClearAllSongs}
                        disabled={songs.length === 0 || isDeletingBatch}
                        title="Delete all songs from this catalog"
                    >
                        <Icon name="trash" size={14} />
                        Clear All
                    </Button>
                </div>
            </div>

            <div class="kj-sm-header">
                <h2>{songbook.name}</h2>
                <span class="kj-sm-header__sub">
                    Manage individual catalog tracks, edit metadata, or perform bulk deletions.
                </span>
                {latestSync && (
                    <output class="kj-sm-header__sub">
                        <strong>Last sync:</strong> {latestSync.label} ({latestSync.processedSongs}/{latestSync.totalSongs} songs)
                        {latestSync.isoTime && (
                            <>
                                {' · '}
                                <time dateTime={latestSync.isoTime}>{latestSync.formattedTime}</time>
                            </>
                        )}
                    </output>
                )}
            </div>

            {error && <ErrorBanner message={error} />}

            <details
                class="card kj-add-song-details"
                open={addSongOpen}
                onToggle={e => setAddSongOpen(e.currentTarget.open)}
            >
                <summary class="kj-add-song-summary">Add New Song</summary>
                <form onSubmit={addSong} class="kj-add-song-body">
                    <div class="kj-sm-add-grid">
                        <input
                            value={songForm.artist}
                            onInput={event => setSongForm(prev => ({ ...prev, artist: event.target.value }))}
                            placeholder="Artist * (e.g. Queen)"
                            required
                        />
                        <input
                            value={songForm.title}
                            onInput={event => setSongForm(prev => ({ ...prev, title: event.target.value }))}
                            placeholder="Title * (e.g. Bohemian Rhapsody)"
                            required
                        />
                        <input
                            value={songForm.disc}
                            onInput={event => setSongForm(prev => ({ ...prev, disc: event.target.value }))}
                            placeholder="Disc / Code (e.g. SC8100-01)"
                        />
                        <input
                            value={songForm.source}
                            onInput={event => setSongForm(prev => ({ ...prev, source: event.target.value }))}
                            placeholder="Publisher / Source (e.g. Sound Choice)"
                        />
                        <input
                            value={songForm.genre}
                            onInput={event => setSongForm(prev => ({ ...prev, genre: event.target.value }))}
                            placeholder="Genre (e.g. Classic Rock)"
                        />
                        <input
                            value={songForm.video_url}
                            onInput={event => setSongForm(prev => ({ ...prev, video_url: event.target.value }))}
                            placeholder="Video URL (optional)"
                        />
                    </div>
                    <Button type="submit" variant="go" size="sm">+ Add Song</Button>
                </form>
            </details>

            {songs.length > 0 && (
                <div class="kj-sm-search-bar">
                    <div class="kj-sm-search-input-wrap">
                        <input
                            type="text"
                            class="kj-dialog-input kj-dialog-input--surface"
                            value={songFilter}
                            onInput={e => setSongFilter(e.target.value)}
                            placeholder="Search by title, artist, disc code, or genre..."
                        />
                    </div>
                    {hiddenCount > 0 && (
                        <select
                            class="kj-dialog-input kj-dialog-input--surface"
                            aria-label="Filter by song visibility"
                            value={visibilityFilter}
                            onChange={e => setVisibilityFilter(e.currentTarget.value)}
                        >
                            <option value="all">All ({songs.length})</option>
                            <option value="visible">Visible ({songs.length - hiddenCount})</option>
                            <option value="hidden">Hidden ({hiddenCount})</option>
                        </select>
                    )}
                    {filteredSongs.length > 0 && (
                        <label class="kj-sm-select-all">
                            <input type="checkbox" checked={isAllSelected} onChange={() => toggleSelectAll(filteredSongs)} />
                            <span>Select All ({filteredSongs.length})</span>
                        </label>
                    )}
                </div>
            )}

            {selectedSongIds.size > 0 && (
                <div class="kj-sm-batch-bar">
                    <span class="kj-sm-selected-count">
                        <Icon name="check" size={14} />
                        {selectedSongIds.size} {selectedSongIds.size === 1 ? 'song' : 'songs'} selected
                    </span>
                    <div class="kj-footer-actions">
                        <Button type="button" variant="secondary" size="sm" onClick={() => setSelectedSongIds(new Set())}>
                            Deselect All
                        </Button>
                        <Button type="button" variant="danger" size="sm" onClick={handleBatchDelete} disabled={isDeletingBatch}>
                            <Icon name="trash" size={14} />
                            {isDeletingBatch ? 'Deleting...' : `Delete (${selectedSongIds.size})`}
                        </Button>
                    </div>
                </div>
            )}

            {songsLoading && <Spinner label="Loading songs..." />}
            {!songsLoading && songs.length === 0 && (
                <p class="kj-sb-empty">
                    No songs in this songbook yet. Add one above or use Assistant Sync to import your library.
                </p>
            )}
            {!songsLoading && songs.length > 0 && filteredSongs.length === 0 && (
                <p class="kj-sb-empty kj-sb-empty--compact">
                    {songFilter.trim()
                        ? `No songs match "${songFilter}"`
                        : visibilityFilter === 'hidden'
                            ? 'No hidden songs in this songbook'
                            : 'No visible songs in this songbook'}
                </p>
            )}

            {!songsLoading && filteredSongs.length > 0 && (
                <div ref={parentRef} class="kj-sm-list-viewport">
                    <div style={{ height: `${rowVirtualizer.getTotalSize()}px`, width: '100%', position: 'relative' }}>
                        {rowVirtualizer.getVirtualItems().map(virtualItem => {
                            const song = filteredSongs[virtualItem.index]
                            if (!song) return null
                            const isSelected = selectedSongIds.has(song.song_id)

                            return (
                                <div
                                    key={song.song_id}
                                    data-index={virtualItem.index}
                                    ref={rowVirtualizer.measureElement}
                                    style={{
                                        position: 'absolute',
                                        top: 0,
                                        left: 0,
                                        width: '100%',
                                        transform: `translateY(${virtualItem.start}px)`,
                                        padding: '4px 0',
                                    }}
                                >
                                    <div class={`card kj-sm-song-card${isSelected ? ' is-selected' : ''}`}>
                                        <input
                                            type="checkbox"
                                            class="kj-sm-checkbox"
                                            checked={isSelected}
                                            onChange={() => toggleSelectSong(song.song_id)}
                                            aria-label={`Select ${song.title || song.label}`}
                                        />
                                        <div class="kj-sm-song-copy">
                                            <div class="kj-sm-song-title-row">
                                                <span class="kj-sm-song-title">
                                                    {song.title || song.label}
                                                </span>
                                                {song.is_available === false && (
                                                    <span class="kj-sm-tag">Hidden</span>
                                                )}
                                                {song.source && (
                                                    <span class="kj-sm-tag">{song.source}</span>
                                                )}
                                                {song.disc && (
                                                    <span class="kj-sm-tag kj-sm-tag--disc">{song.disc}</span>
                                                )}
                                                {song.genre && (
                                                    <span class="kj-sm-tag kj-sm-tag--genre">{song.genre}</span>
                                                )}
                                            </div>
                                            <div class="kj-sm-song-artist">
                                                {song.artist}
                                            </div>
                                        </div>
                                        <div class="kj-sm-song-actions">
                                            <Button
                                                type="button"
                                                variant="secondary"
                                                size="sm"
                                                onClick={() => toggleSongVisibility(song)}
                                                aria-label={`${song.is_available === false ? 'Show' : 'Hide'} ${song.title || song.label}`}
                                                title={song.is_available === false ? 'Show to singers' : 'Hide from singers'}
                                            >
                                                {song.is_available === false ? 'Show' : 'Hide'}
                                            </Button>
                                            <Button
                                                type="button"
                                                variant="secondary"
                                                size="sm"
                                                onClick={() => openEditSong(song)}
                                            >
                                                Edit
                                            </Button>
                                            <Button
                                                type="button"
                                                variant="danger"
                                                size="sm"
                                                icon="trash"
                                                onClick={() => deleteSong(song)}
                                                aria-label={`Delete ${song.title || song.label}`}
                                                title="Delete song"
                                            />
                                        </div>
                                    </div>
                                </div>
                            )
                        })}
                    </div>
                </div>
            )}

            <EditSongModal
                editingSong={editingSong}
                onChange={setEditingSong}
                onClose={() => setEditingSong(null)}
                onSave={saveEditedSong}
            />
        </div>
    )
}
