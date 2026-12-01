import { countLabel } from '../../../utils/plural.js'
import { LetterBar } from '../../../components/LetterBar.jsx'
import { Spinner } from '../../../components/Spinner.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../Kiosk.css'

function getCountSummary({
    viewMode,
    isSearching,
    displaySongsCount,
    catalogTotal,
    artistGroupsCount,
    uniqueArtistsCount,
}) {
    if (viewMode === 'songs') {
        return isSearching ? countLabel(displaySongsCount, 'result') : countLabel(catalogTotal, 'song')
    }
    if (isSearching) {
        return countLabel(artistGroupsCount, 'result')
    }
    return uniqueArtistsCount !== null ? countLabel(uniqueArtistsCount, 'artist') : 'Loading artists...'
}

function ViewModeTab({ active, icon, label, onClick }) {
    return (
        <button
            type="button"
            onClick={onClick}
            class={`kiosk-tab${active ? ' is-active' : ''}`}
        >
            <Icon name={icon} size={15} />
            <span>{label}</span>
        </button>
    )
}

function RequestButton({ statusInfo, compact = false }) {
    if (statusInfo.isEnded) return null
    const cls = [
        'btn btn-sm',
        statusInfo.isPaused ? 'btn-secondary is-paused' : 'btn-go-outline',
        'kiosk-req-btn',
        compact ? 'is-compact' : '',
    ].filter(Boolean).join(' ')
    return (
        <button
            type="button"
            aria-disabled={statusInfo.isPaused ? 'true' : undefined}
            class={cls}
        >
            {statusInfo.requestButtonLabel}
        </button>
    )
}

function EmptyCatalogState({ isSearching, query, onClearQuery, searchEmptyText, browseEmptyText }) {
    return (
        <div class="kiosk-empty">
            {isSearching ? (
                <>
                    <p class="kiosk-empty__lead">{searchEmptyText(query)}</p>
                    <button type="button" class="btn btn-secondary" onClick={onClearQuery}>Clear Search</button>
                </>
            ) : (
                <p>{browseEmptyText}</p>
            )}
        </div>
    )
}

function KioskSongList({
    songListRef,
    loadingSongs,
    displaySongs,
    statusInfo,
    onSelectSong,
    isSearching,
    query,
    onClearQuery,
}) {
    return (
        <div ref={songListRef} class="kiosk-list">
            {loadingSongs ? (
                <div class="kiosk-list__loading">
                    <Spinner label="Loading..." />
                </div>
            ) : (
                <div class="kiosk-list__stack">
                    {displaySongs.map((song, i) => (
                        <div
                            key={song.song_id || song.id || `${song.artist}-${song.title}-${i}`}
                            onClick={statusInfo.isEnded ? undefined : () => onSelectSong(song)}
                            class={`kiosk-song-row${statusInfo.isEnded ? ' is-ended' : ''}`}
                        >
                            <div>
                                <div class="kiosk-song-row__title">
                                    {song.title || song.label}
                                </div>
                                <div class="kiosk-song-row__artist">
                                    {song.artist}
                                </div>
                            </div>
                            <RequestButton statusInfo={statusInfo} />
                        </div>
                    ))}
                    {displaySongs.length === 0 && (
                        <EmptyCatalogState
                            isSearching={isSearching}
                            query={query}
                            onClearQuery={onClearQuery}
                            searchEmptyText={(q) => `No songs found matching "${q}"`}
                            browseEmptyText="No songs in this letter"
                        />
                    )}
                </div>
            )}
        </div>
    )
}

function KioskArtistGroupCard({
    group,
    isExpanded,
    groupSongs,
    isLoadingSongs,
    statusInfo,
    onToggleArtistExpand,
    onSelectSong,
}) {
    return (
        <div class="kiosk-artist-card">
            <div
                class="kiosk-artist-card__head"
                onClick={() => onToggleArtistExpand(group.norm)}
                onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault()
                        onToggleArtistExpand(group.norm)
                    }
                }}
            >
                <div>
                    <div class="kiosk-artist-card__name">
                        {group.artist}
                    </div>
                    <div class="kiosk-artist-card__count">
                        {group.count} {group.count === 1 ? 'song' : 'songs'}
                    </div>
                </div>
                <div class="kiosk-artist-card__right">
                    {isLoadingSongs && <Spinner size="sm" />}
                    <span class={`kiosk-artist-card__chevron${isExpanded ? ' is-expanded' : ''}`}>
                        <Icon name="chevronDown" size={16} />
                    </span>
                </div>
            </div>
            {isExpanded && (
                <div class="kiosk-artist-card__songs">
                    {groupSongs.map((song, si) => (
                        <div
                            key={song.song_id || song.id || `${song.artist}-${song.title}-${si}`}
                            onClick={statusInfo.isEnded ? undefined : () => onSelectSong(song)}
                            class={`kiosk-artist-song${statusInfo.isEnded ? ' is-ended' : ''}`}
                        >
                            <span class="kiosk-artist-song__title">
                                {song.title || song.label}
                            </span>
                            <RequestButton statusInfo={statusInfo} compact />
                        </div>
                    ))}
                    {groupSongs.length === 0 && !isLoadingSongs && (
                        <div class="kiosk-artist-song__empty">
                            Loading songs...
                        </div>
                    )}
                </div>
            )}
        </div>
    )
}

function KioskArtistList({
    artistListRef,
    artistGroups,
    expandedArtists,
    expandedArtistSongs,
    loadingArtistSongs,
    statusInfo,
    onToggleArtistExpand,
    onSelectSong,
    isSearching,
    query,
    onClearQuery,
}) {
    return (
        <div ref={artistListRef} class="kiosk-list">
            <div class="kiosk-list__stack">
                {artistGroups.map((group) => {
                    const isExpanded = expandedArtists.has(group.norm)
                    const groupSongs = isExpanded
                        ? (expandedArtistSongs[group.norm] || group.songs)
                        : group.songs
                    return (
                        <KioskArtistGroupCard
                            key={group.norm}
                            group={group}
                            isExpanded={isExpanded}
                            groupSongs={groupSongs}
                            isLoadingSongs={Boolean(loadingArtistSongs[group.norm])}
                            statusInfo={statusInfo}
                            onToggleArtistExpand={onToggleArtistExpand}
                            onSelectSong={onSelectSong}
                        />
                    )
                })}
                {artistGroups.length === 0 && (
                    <EmptyCatalogState
                        isSearching={isSearching}
                        query={query}
                        onClearQuery={onClearQuery}
                        searchEmptyText={(q) => `No artists found for "${q}"`}
                        browseEmptyText="No artists in this letter"
                    />
                )}
            </div>
        </div>
    )
}

export function KioskCatalogView({
    eventStatus,
    viewMode = 'songs',
    onSelectViewMode,
    catalogTotal = 0,
    uniqueArtistsCount = 0,
    indexing = false,
    loadingSongs = false,
    activeLetter = 'A',
    letterCounts = {},
    onSelectLetter,
    activeArtistLetter = 'A',
    artistLetterCounts = {},
    onSelectArtistLetter,
    isSearching = false,
    displaySongs = [],
    artistGroups = [],
    expandedArtists = new Set(),
    expandedArtistSongs = {},
    loadingArtistSongs = {},
    query = '',
    onClearQuery,
    onSelectSong,
    onToggleArtistExpand,
    songListRef,
    artistListRef,
}) {
    const statusInfo = getShowStatusInfo(eventStatus)
    const artistTabCount = uniqueArtistsCount !== null ? ` (${uniqueArtistsCount})` : ''
    const countSummary = getCountSummary({
        viewMode,
        isSearching,
        displaySongsCount: displaySongs.length,
        catalogTotal,
        artistGroupsCount: artistGroups.length,
        uniqueArtistsCount,
    })

    return (
        <div class="kiosk-catalog">
            <div class="kiosk-tabs">
                <ViewModeTab
                    active={viewMode === 'songs'}
                    icon="music"
                    label={`Songs (${catalogTotal})`}
                    onClick={() => onSelectViewMode('songs')}
                />
                <ViewModeTab
                    active={viewMode === 'artists'}
                    icon="mic"
                    label={`By Artist${artistTabCount}`}
                    onClick={() => onSelectViewMode('artists')}
                />
                <div class="kiosk-tabs__spacer" />
                {indexing && <Spinner size="sm" />}
            </div>

            {!isSearching && viewMode === 'songs' && (
                <LetterBar
                    activeLetter={activeLetter}
                    letterCounts={letterCounts}
                    onSelectLetter={onSelectLetter}
                    itemType="songs"
                />
            )}
            {!isSearching && viewMode === 'artists' && (
                <LetterBar
                    activeLetter={activeArtistLetter}
                    letterCounts={artistLetterCounts}
                    onSelectLetter={onSelectArtistLetter}
                    itemType="artists"
                />
            )}

            <div class="kiosk-count-row">
                {countSummary}
            </div>

            {viewMode === 'songs' && (
                <KioskSongList
                    songListRef={songListRef}
                    loadingSongs={loadingSongs}
                    displaySongs={displaySongs}
                    statusInfo={statusInfo}
                    onSelectSong={onSelectSong}
                    isSearching={isSearching}
                    query={query}
                    onClearQuery={onClearQuery}
                />
            )}

            {viewMode === 'artists' && (
                <KioskArtistList
                    artistListRef={artistListRef}
                    artistGroups={artistGroups}
                    expandedArtists={expandedArtists}
                    expandedArtistSongs={expandedArtistSongs}
                    loadingArtistSongs={loadingArtistSongs}
                    statusInfo={statusInfo}
                    onToggleArtistExpand={onToggleArtistExpand}
                    onSelectSong={onSelectSong}
                    isSearching={isSearching}
                    query={query}
                    onClearQuery={onClearQuery}
                />
            )}
        </div>
    )
}
