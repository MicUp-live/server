import { useRef } from 'preact/hooks'
import { useVirtualizer } from '@tanstack/react-virtual'
import { highlightMatch } from '../../../search/catalogIndex.js'
import { isFavoriteSong, getFavoriteSong } from '../../../utils/favoritesStore.js'
import { showToast } from '../../../components/Toast.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import '../SingerCatalog.css'

function HighlightedText({ segments }) {
    let offset = 0
    return segments.map((segment) => {
        const key = `${offset}:${segment.text}`
        offset += segment.text.length
        return segment.highlight ? (
            <mark key={key} class="singer-highlight">
                {segment.text}
            </mark>
        ) : (
            segment.text
        )
    })
}

function FavoriteButton({ isFav, titleText, onClick }) {
    return (
        <button
            type="button"
            onClick={onClick}
            title={isFav ? 'Favorited track (tap to remove)' : 'Save track to favorites'}
            aria-label={isFav ? `Favorited: ${titleText}` : `Favorite ${titleText}`}
            class={`singer-star-btn${isFav ? ' is-fav' : ''}`}
        >
            {isFav ? '★' : '☆'}
        </button>
    )
}

function SongMetaBadges({ song, prefKey, allowKeyChange }) {
    const versionCount = song.versions?.length || 0
    const showVersions = versionCount > 1
    const showGenre = Boolean(song.genre)
    const showPrefKey = prefKey !== 0 && allowKeyChange !== false

    if (!showVersions && !showGenre && !showPrefKey) {
        return null
    }

    const keyLabel = prefKey > 0 ? `+${prefKey}♯` : `${prefKey}♭`

    return (
        <div class="song-catalog-meta">
            {showVersions && (
                <span class="singer-chip-version">
                    {versionCount} versions
                </span>
            )}
            {showGenre && (
                <span class="singer-chip-genre">
                    {song.genre}
                </span>
            )}
            {showPrefKey && (
                <span class="singer-chip-key">
                    Key: {keyLabel}
                </span>
            )}
        </div>
    )
}

function RequestSongButton({ event, statusInfo, song, onSelectSong }) {
    if (!event || statusInfo.isEnded) {
        return null
    }

    const { isPaused, requestBlockedMessage, requestButtonLabel } = statusInfo

    const handleClick = () => {
        if (isPaused) {
            showToast(requestBlockedMessage, 'info')
            return
        }
        onSelectSong(song)
    }

    return (
        <button
            type="button"
            aria-disabled={isPaused ? 'true' : undefined}
            title={isPaused ? requestBlockedMessage : undefined}
            onClick={handleClick}
            class={`btn btn-sm ${isPaused ? 'btn-secondary is-paused' : 'btn-go-outline'} singer-request-btn`}
        >
            {requestButtonLabel}
        </button>
    )
}

function CatalogSongRow({
    song,
    virtualItem,
    measureElement,
    isSearching,
    query,
    event,
    statusInfo,
    onSelectSong,
    onToggleFavorite,
}) {
    const titleText = song.title || song.label || ''
    const artistText = song.artist || ''
    const isFav = isFavoriteSong(song.artist, titleText)
    const favItem = isFav ? getFavoriteSong(song.artist, titleText) : null
    const prefKey = favItem?.preferred_key || 0

    const titleHighlights = isSearching
        ? highlightMatch(titleText, query)
        : [{ text: titleText, highlight: false }]
    const artistHighlights = isSearching && artistText
        ? highlightMatch(artistText, query)
        : [{ text: artistText, highlight: false }]

    return (
        <div
            key={virtualItem.key}
            ref={measureElement}
            data-index={virtualItem.index}
            class="singer-row-item"
            style={{
                position: 'absolute',
                top: 0,
                left: 0,
                width: '100%',
                transform: `translateY(${virtualItem.start}px)`,
            }}
        >
            <div class={`singer-song-row${isFav ? ' is-fav' : ''}`}>
                <FavoriteButton
                    isFav={isFav}
                    titleText={titleText}
                    onClick={(e) => onToggleFavorite(e, song)}
                />

                <div class="song-catalog-copy">
                    <div class="song-catalog-title">
                        <HighlightedText segments={titleHighlights} />
                    </div>
                    <div class="song-catalog-artist">
                        {artistText && (
                            <span>
                                <HighlightedText segments={artistHighlights} />
                            </span>
                        )}
                    </div>
                    <SongMetaBadges
                        song={song}
                        prefKey={prefKey}
                        allowKeyChange={event?.allow_key_change}
                    />
                </div>
                <div class="singer-row-actions">
                    <RequestSongButton
                        event={event}
                        statusInfo={statusInfo}
                        song={song}
                        onSelectSong={onSelectSong}
                    />
                </div>
            </div>
        </div>
    )
}

export function CatalogSongsView({
    displaySongs = [],
    query = '',
    isSearching = false,
    event,
    onSelectSong,
    onToggleFavorite,
    onRequestWriteIn,
}) {
    const parentRef = useRef(null)
    const statusInfo = getShowStatusInfo(event)

    const rowVirtualizer = useVirtualizer({
        count: displaySongs.length,
        getScrollElement: () => parentRef.current,
        estimateSize: () => 76,
        overscan: 8,
    })

    if (displaySongs.length === 0) {
        return (
            <div class="catalog-empty">
                <p class="catalog-empty__text">
                    {isSearching ? `No results for "${query}"` : 'No songs in this songbook yet'}
                </p>
                {isSearching && event?.allow_write_ins && !statusInfo.isEnded && onRequestWriteIn && (
                    <button
                        type="button"
                        aria-disabled={statusInfo.isPaused ? 'true' : undefined}
                        title={statusInfo.isPaused ? statusInfo.requestBlockedMessage : undefined}
                        class={`ui-btn ui-btn--md ui-btn--wrap ui-btn--block ${statusInfo.isPaused ? 'ui-btn--secondary' : 'ui-btn--go-outline'}`}
                        data-testid="singer-write-in-cta"
                        onClick={() => {
                            if (statusInfo.isPaused) {
                                showToast(statusInfo.requestBlockedMessage, 'info')
                                return
                            }
                            onRequestWriteIn(query.trim())
                        }}
                    >
                        {statusInfo.isPaused ? statusInfo.submitButtonLabel : `Request "${query.trim()}" as a Write-In`}
                    </button>
                )}
            </div>
        )
    }

    return (
        <div ref={parentRef} class="singer-scroll-list">
            <div
                style={{
                    height: `${rowVirtualizer.getTotalSize()}px`,
                    width: '100%',
                    position: 'relative',
                }}
            >
                {rowVirtualizer.getVirtualItems().map((virtualItem) => {
                    const song = displaySongs[virtualItem.index]
                    if (!song) return null

                    return (
                        <CatalogSongRow
                            key={virtualItem.key}
                            song={song}
                            virtualItem={virtualItem}
                            measureElement={rowVirtualizer.measureElement}
                            isSearching={isSearching}
                            query={query}
                            event={event}
                            statusInfo={statusInfo}
                            onSelectSong={onSelectSong}
                            onToggleFavorite={onToggleFavorite}
                        />
                    )
                })}
            </div>
        </div>
    )
}
