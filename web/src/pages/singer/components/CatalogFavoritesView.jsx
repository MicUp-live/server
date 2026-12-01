import { songKey, isFavoriteSong, getFavoriteSong } from '../../../utils/favoritesStore.js'
import { showToast } from '../../../components/Toast.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../SingerCatalog.css'

export function CatalogFavoritesView({
    isRepertoireEmpty = false,
    isSearching = false,
    query = '',
    displayedFavoriteArtists = [],
    displayedTonightSongs = [],
    displayedOffBookSongs = [],
    displayedOffBookArtists = [],
    expandedArtists = new Set(),
    loadingArtistSongs = {},
    event,
    onToggleArtistExpand,
    onToggleArtistFavorite,
    onToggleSongFavorite,
    onSelectSong,
    onSwitchToSongs,
}) {
    const statusInfo = getShowStatusInfo(event)

    const handleRequestClick = (song) => {
        if (!event || statusInfo.isEnded) return
        if (statusInfo.isPaused) {
            showToast(statusInfo.requestBlockedMessage, 'info')
            return
        }
        onSelectSong?.(song)
    }

    return (
        <div class="singer-scroll-list">
            {isRepertoireEmpty ? (
                <div class="singer-fav-empty">
                    <div class="singer-fav-empty__icon" aria-hidden="true">
                        <Icon name="star" size={36} />
                    </div>
                    <h3 class="singer-fav-empty__title">Your Repertoire is Empty</h3>
                    <p class="singer-fav-empty__desc">
                        Tap the ☆ star icon on any song or artist in the songbook to save your go-to tracks.
                        Your favorites and pitch key adjustments will follow you automatically across every MicUp show!
                    </p>
                    <button type="button" onClick={onSwitchToSongs} class="btn btn-secondary btn-sm">
                        Browse Songbook →
                    </button>
                </div>
            ) : isSearching && displayedFavoriteArtists.length === 0 && displayedTonightSongs.length === 0 && displayedOffBookSongs.length === 0 && displayedOffBookArtists.length === 0 ? (
                <p class="singer-empty-msg">
                    No favorites matching "{query}"
                </p>
            ) : (
                <div>
                    {displayedFavoriteArtists.length > 0 && (
                        <div class="singer-fav-section">
                            <div class="singer-fav-section__title">
                                <span>★ Favorite Artists Tonight ({displayedFavoriteArtists.length})</span>
                            </div>
                            {displayedFavoriteArtists.map(group => {
                                const isExpanded = expandedArtists.has(group.norm)
                                return (
                                    <div key={group.norm} id={`fav-artist-card-${group.norm}`} class="singer-artist-card is-fav">
                                        <div
                                            class="singer-artist-card__head"
                                            onClick={() => onToggleArtistExpand?.(group.norm)}
                                            onKeyDown={(e) => {
                                                if (e.target.closest('button')) return
                                                if (e.key === 'Enter' || e.key === ' ') {
                                                    e.preventDefault()
                                                    onToggleArtistExpand?.(group.norm)
                                                }
                                            }}
                                        >
                                            <div class="singer-artist-card__left">
                                                <button
                                                    type="button"
                                                    onClick={(e) => onToggleArtistFavorite?.(e, group.artist)}
                                                    title="Favorited artist (tap to unfavorite)"
                                                    aria-label={`Unfavorite ${group.artist}`}
                                                    class="singer-star-btn singer-star-btn--sm is-fav"
                                                >
                                                    ★
                                                </button>
                                                <div class="singer-artist-card__name">
                                                    {group.artist}
                                                </div>
                                                <span class="singer-artist-fav-pill">Favorite Artist</span>
                                            </div>

                                            <div class="singer-artist-card__right">
                                                <span class="singer-artist-count-pill">
                                                    {group.count} {group.count === 1 ? 'song' : 'songs'}
                                                </span>
                                                <span class={`singer-artist-chevron${isExpanded ? ' is-expanded' : ''}`}>
                                                    <Icon name="chevronDown" size={16} />
                                                </span>
                                            </div>
                                        </div>

                                        {isExpanded && (
                                            <div class="singer-artist-songs">
                                                {loadingArtistSongs[group.norm] ? (
                                                    <div class="singer-artist-songs__state">Loading songs...</div>
                                                ) : group.songs.length === 0 ? (
                                                    <div class="singer-artist-songs__state">No songs found</div>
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
                                                                        onClick={(e) => onToggleSongFavorite?.(e, song)}
                                                                        class={`singer-star-btn singer-star-btn--sm${isSongFav ? ' is-fav' : ''}`}
                                                                        title={isSongFav ? 'Favorited' : 'Add to favorites'}
                                                                    >
                                                                        {isSongFav ? '★' : '☆'}
                                                                    </button>
                                                                    <div class="singer-artist-song-row__copy">
                                                                        <div class="singer-artist-song-row__title">{titleText}</div>
                                                                        <div class="singer-artist-song-row__meta">
                                                                            {song.genre && <span class="singer-chip-genre">{song.genre}</span>}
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
                                                                            onClick={() => handleRequestClick(song)}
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
                    )}

                    <div class="singer-fav-section">
                        <div class="singer-fav-section__title">
                            <span>★ Favorite Songs Tonight ({displayedTonightSongs.length})</span>
                        </div>
                        {displayedTonightSongs.length === 0 ? (
                            <div class="singer-fav-none">
                                {displayedFavoriteArtists.length > 0 ? "You have favorite artists above, but no individual favorite tracks saved in tonight's book." : "None of your saved favorite tracks are in tonight's catalog. Check out the other songs below!"}
                            </div>
                        ) : (
                            displayedTonightSongs.map(song => {
                                const titleText = song.title || song.label || ''
                                const favInfo = getFavoriteSong(song.artist, titleText)
                                const prefKey = favInfo?.preferred_key || 0

                                return (
                                    <div key={song.song_id || song.id || titleText} class="singer-song-row is-fav singer-song-row--highlighted">
                                        <div class="singer-artist-song-row__left">
                                            <button
                                                type="button"
                                                onClick={(e) => onToggleSongFavorite?.(e, song)}
                                                title="Remove from favorites"
                                                class="singer-star-btn is-fav"
                                            >
                                                ★
                                            </button>
                                            <div class="song-catalog-copy">
                                                <div class="song-catalog-title">{titleText}</div>
                                                <div class="song-catalog-meta">
                                                    <span class="song-catalog-artist">{song.artist}</span>
                                                    {prefKey !== 0 && (event?.allow_key_change !== false) ? (
                                                        <span class="singer-chip-key">
                                                            Key: {prefKey > 0 ? `+${prefKey}♯` : `${prefKey}♭`}
                                                        </span>
                                                    ) : (
                                                        <span class="singer-fav-pitch-default">Standard Pitch</span>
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
                                                    onClick={() => handleRequestClick(song)}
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

                    {(displayedOffBookSongs.length > 0 || displayedOffBookArtists.length > 0) && (
                        <div class="singer-fav-section singer-fav-section--offbook">
                            <div class="singer-fav-section__title singer-fav-section__title--dim">
                                <span>Other Saved Favorites ({displayedOffBookSongs.length + displayedOffBookArtists.length} not in tonight's catalog)</span>
                            </div>
                            <div class="singer-offbook-box">
                                {displayedOffBookArtists.map(favArtist => (
                                    <div key={`offbook-artist-${favArtist.normalized}`} class="singer-offbook-row">
                                        <div class="singer-row-actions">
                                            <button
                                                type="button"
                                                onClick={(e) => onToggleArtistFavorite?.(e, favArtist.display_name)}
                                                class="singer-star-btn singer-star-btn--sm is-fav"
                                                title="Remove from favorites"
                                            >
                                                ★
                                            </button>
                                            <div>
                                                <div class="singer-offbook-name">{favArtist.display_name}</div>
                                                <div class="singer-offbook-sub">Favorite Artist</div>
                                            </div>
                                        </div>
                                        <span class="singer-offbook-note">No tracks in this book</span>
                                    </div>
                                ))}
                                {displayedOffBookSongs.map(fav => (
                                    <div key={songKey(fav.artist, fav.title)} class="singer-offbook-row">
                                        <div>
                                            <div class="singer-offbook-name">{fav.display_title || fav.title}</div>
                                            <div class="singer-offbook-sub">
                                                {fav.display_artist || fav.artist}
                                                {fav.preferred_key !== 0 && (
                                                    <span class="singer-offbook-key">
                                                        ({fav.preferred_key > 0 ? `+${fav.preferred_key}♯` : `${fav.preferred_key}♭`})
                                                    </span>
                                                )}
                                            </div>
                                        </div>
                                        <span class="singer-offbook-note">Unavailable tonight</span>
                                    </div>
                                ))}
                            </div>
                        </div>
                    )}
                </div>
            )}
        </div>
    )
}
