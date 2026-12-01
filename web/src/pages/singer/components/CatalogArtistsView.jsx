import { useRef } from 'preact/hooks'
import { isFavoriteSong, getFavoriteSong } from '../../../utils/favoritesStore.js'
import { showToast } from '../../../components/Toast.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../SingerCatalog.css'

export function CatalogArtistsView({
    artistGroups = [],
    query = '',
    expandedArtists = new Set(),
    loadingArtistSongs = {},
    event,
    onToggleArtistExpand,
    onToggleArtistFavorite,
    onToggleSongFavorite,
    onSelectSong,
}) {
    const artistParentRef = useRef(null)
    const statusInfo = getShowStatusInfo(event)

    if (artistGroups.length === 0) {
        return (
            <p class="singer-empty-msg">
                {query ? `No artists matching "${query}"` : 'No artists in this catalog yet'}
            </p>
        )
    }

    return (
        <div ref={artistParentRef} class="singer-scroll-list">
            {artistGroups.map(group => {
                const isExpanded = expandedArtists.has(group.norm)
                const isArtistFav = group.isFav

                return (
                    <div
                        key={group.norm}
                        id={`artist-card-${group.norm}`}
                        class={`singer-artist-card${isArtistFav ? ' is-fav' : ''}`}
                    >
                        <div
                            class="singer-artist-card__head"
                            onClick={() => onToggleArtistExpand(group.norm)}
                            onKeyDown={(e) => {
                                if (e.target.closest('button')) return
                                if (e.key === 'Enter' || e.key === ' ') {
                                    e.preventDefault()
                                    onToggleArtistExpand(group.norm)
                                }
                            }}
                        >
                            <div class="singer-artist-card__left">
                                <button
                                    type="button"
                                    onClick={(e) => onToggleArtistFavorite(e, group.artist)}
                                    title={isArtistFav ? 'Favorited artist (tap to unfavorite)' : 'Star this artist'}
                                    aria-label={isArtistFav ? `Unfavorite ${group.artist}` : `Favorite ${group.artist}`}
                                    class={`singer-star-btn singer-star-btn--sm${isArtistFav ? ' is-fav' : ''}`}
                                >
                                    {isArtistFav ? '★' : '☆'}
                                </button>
                                <div class="singer-artist-card__name">
                                    {group.artist}
                                </div>
                                {isArtistFav && (
                                    <span class="singer-artist-fav-pill">
                                        Favorite
                                    </span>
                                )}
                            </div>

                            <div class="singer-artist-card__right">
                                <span class="singer-artist-count-pill">
                                    {group.count || group.songs.length} {(group.count || group.songs.length) === 1 ? 'song' : 'songs'}
                                </span>
                                <span class={`singer-artist-chevron${isExpanded ? ' is-expanded' : ''}`}>
                                    <Icon name="chevronDown" size={16} />
                                </span>
                            </div>
                        </div>

                        {isExpanded && (
                            <div class="singer-artist-songs">
                                {loadingArtistSongs[group.norm] ? (
                                    <div class="singer-artist-songs__state">
                                        Loading songs...
                                    </div>
                                ) : group.songs.length === 0 ? (
                                    <div class="singer-artist-songs__state">
                                        No songs found
                                    </div>
                                ) : (
                                    group.songs.map(song => {
                                        const titleText = song.title || song.label || ''
                                        const isSongFav = isFavoriteSong(song.artist, titleText)
                                        const favInfo = isSongFav ? getFavoriteSong(song.artist, titleText) : null
                                        const keyMem = favInfo?.preferred_key || 0

                                        return (
                                            <div key={song.song_id || song.id || titleText} class="singer-artist-song-row">
                                                <div class="singer-artist-song-row__left">
                                                    <button
                                                        type="button"
                                                        onClick={(e) => onToggleSongFavorite(e, song)}
                                                        class={`singer-star-btn singer-star-btn--sm${isSongFav ? ' is-fav' : ''}`}
                                                        title={isSongFav ? 'Favorited' : 'Add to favorites'}
                                                    >
                                                        {isSongFav ? '★' : '☆'}
                                                    </button>
                                                    <div class="singer-artist-song-row__copy">
                                                        <div class="singer-artist-song-row__title">
                                                            {titleText}
                                                        </div>
                                                        <div class="singer-artist-song-row__meta">
                                                            {song.versions?.length > 1 && (
                                                                <span class="singer-chip-version">
                                                                    {song.versions.length} versions
                                                                </span>
                                                            )}
                                                            {song.genre && (
                                                                <span class="singer-chip-genre">
                                                                    {song.genre}
                                                                </span>
                                                            )}
                                                            {keyMem !== 0 && (event?.allow_key_change !== false) && (
                                                                <span class="singer-chip-key">
                                                                    Key: {keyMem > 0 ? `+${keyMem}♯` : `${keyMem}♭`}
                                                                </span>
                                                            )}
                                                        </div>
                                                    </div>
                                                </div>

                                                <div class="singer-row-actions">
                                                    {event && !statusInfo.isEnded && (
                                                        <button
                                                            type="button"
                                                            aria-disabled={statusInfo.isPaused ? 'true' : undefined}
                                                            title={statusInfo.isPaused ? statusInfo.requestBlockedMessage : undefined}
                                                            onClick={() => {
                                                                if (statusInfo.isPaused) {
                                                                    showToast(statusInfo.requestBlockedMessage, 'info')
                                                                    return
                                                                }
                                                                onSelectSong(song)
                                                            }}
                                                            class={`btn btn-sm ${statusInfo.isPaused ? 'btn-secondary is-paused' : 'btn-go-outline'} singer-request-btn`}
                                                        >
                                                            {statusInfo.requestButtonLabel}
                                                        </button>
                                                    )}
                                                </div>
                                            </div>
                                        )
                                    })
                                )}
                            </div>
                        )}
                    </div>
                )
            })}
        </div>
    )
}
