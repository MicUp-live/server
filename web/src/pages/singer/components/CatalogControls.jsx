import { countLabel } from '../../../utils/plural.js'
import { LetterBar } from '../../../components/LetterBar.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../SingerCatalog.css'

const SEARCH_PLACEHOLDERS = {
    artists: 'Filter artists or anthems...',
    favorites: 'Search your favorites...',
}

function getSearchPlaceholder(viewMode) {
    return SEARCH_PLACEHOLDERS[viewMode] || 'Find your anthem (title or artist)...'
}

function pluralize(count, singular, plural) {
    return count === 1 ? singular : plural
}

function getSongsCountLabel({ isSearching, displaySongsCount, activeLetter, totalSongs }) {
    if (isSearching) {
        return countLabel(displaySongsCount, 'result')
    }
    if (activeLetter) {
        return `${displaySongsCount} ${pluralize(displaySongsCount, 'song', 'songs')} in ${activeLetter}`
    }
    return countLabel(totalSongs, 'song')
}

function getArtistsCountLabel({ isSearching, artistGroupsCount, uniqueArtistsCount }) {
    if (isSearching) {
        return countLabel(artistGroupsCount, 'result')
    }
    if (uniqueArtistsCount !== null) {
        return countLabel(uniqueArtistsCount, 'artist')
    }
    return 'Loading artists...'
}

function getFavoritesCountLabel({
    isSearching,
    displayedTonightSongsCount,
    displayedFavoriteArtistsCount,
    tonightFavoriteSongsCount,
    favoriteArtistsCount,
}) {
    if (isSearching) {
        return countLabel(displayedTonightSongsCount + displayedFavoriteArtistsCount, 'result')
    }
    const songWord = pluralize(tonightFavoriteSongsCount, 'song', 'songs')
    const artistWord = pluralize(favoriteArtistsCount, 'artist', 'artists')
    return `${tonightFavoriteSongsCount} ${songWord} • ${favoriteArtistsCount} ${artistWord} ready to sing tonight`
}

function getCountSummary(props) {
    if (props.viewMode === 'songs') {
        return getSongsCountLabel(props)
    }
    if (props.viewMode === 'artists') {
        return getArtistsCountLabel(props)
    }
    if (props.viewMode === 'favorites') {
        return getFavoritesCountLabel({
            ...props,
            favoriteArtistsCount: props.catalogFavoriteArtists.length,
        })
    }
    return null
}

function FavoriteArtistChip({ artist, isSelected, onSelect }) {
    return (
        <button
            type="button"
            onClick={() => onSelect(isSelected ? null : artist.display_name)}
            class={`singer-fav-chip${isSelected ? ' is-selected' : ''}`}
        >
            <span>★ {artist.display_name}</span>
            <span class="singer-fav-chip__count">({artist.songCount})</span>
        </button>
    )
}

function FavoriteArtistChips({ catalogFavoriteArtists, activeArtistFilter, onSelectArtistFilter }) {
    if (catalogFavoriteArtists.length === 0) {
        return null
    }

    const isAllSelected = !activeArtistFilter

    return (
        <div class="singer-fav-chips">
            <span class="singer-fav-chips__label">
                Favorites:
            </span>
            <button
                type="button"
                onClick={() => onSelectArtistFilter(null)}
                class={`singer-fav-chip${isAllSelected ? ' is-selected' : ''}`}
            >
                All
            </button>
            {catalogFavoriteArtists.map(fa => (
                <FavoriteArtistChip
                    key={fa.normalized}
                    artist={fa}
                    isSelected={activeArtistFilter === fa.display_name}
                    onSelect={onSelectArtistFilter}
                />
            ))}
        </div>
    )
}

function CatalogLetterBar({
    viewMode,
    isSearching,
    activeLetter,
    letterCounts,
    onSelectLetter,
    activeArtistLetter,
    artistLetterCounts,
    onSelectArtistLetter,
}) {
    if (isSearching) {
        return null
    }
    if (viewMode === 'songs') {
        return (
            <LetterBar
                activeLetter={activeLetter}
                letterCounts={letterCounts}
                onSelectLetter={onSelectLetter}
                itemType="songs"
            />
        )
    }
    if (viewMode === 'artists') {
        return (
            <LetterBar
                activeLetter={activeArtistLetter}
                letterCounts={artistLetterCounts}
                onSelectLetter={onSelectArtistLetter}
                itemType="artists"
            />
        )
    }
    return null
}

export function CatalogControls({
    viewMode = 'songs',
    query = '',
    onQueryChange,
    onClearQuery,
    isSearching = false,
    catalogFavoriteArtists = [],
    activeArtistFilter = null,
    onSelectArtistFilter,
    activeLetter = 'A',
    letterCounts = {},
    onSelectLetter,
    activeArtistLetter = 'A',
    artistLetterCounts = {},
    onSelectArtistLetter,
    displaySongsCount = 0,
    totalSongs = 0,
    artistGroupsCount = 0,
    uniqueArtistsCount = 0,
    tonightFavoriteSongsCount = 0,
    displayedTonightSongsCount = 0,
    displayedFavoriteArtistsCount = 0,
    onExpandAllArtists,
    onCollapseAllArtists,
}) {
    const countSummary = getCountSummary({
        viewMode,
        isSearching,
        displaySongsCount,
        activeLetter,
        totalSongs,
        artistGroupsCount,
        uniqueArtistsCount,
        displayedTonightSongsCount,
        displayedFavoriteArtistsCount,
        tonightFavoriteSongsCount,
        catalogFavoriteArtists,
    })

    return (
        <div class="singer-controls">
            {viewMode !== 'favorites' && (
                <FavoriteArtistChips
                    catalogFavoriteArtists={catalogFavoriteArtists}
                    activeArtistFilter={activeArtistFilter}
                    onSelectArtistFilter={onSelectArtistFilter}
                />
            )}

            <div class="singer-search-wrap">
                <label htmlFor="catalog-search" class="sr-only">Search songs</label>
                <div class="singer-search-box">
                    <Icon name="search" size={16} class="singer-search-icon" />
                    <input
                        id="catalog-search"
                        type="text"
                        class={`singer-search-input${query ? ' has-clear' : ''}`}
                        placeholder={getSearchPlaceholder(viewMode)}
                        value={query}
                        onInput={(e) => onQueryChange(e.target.value)}
                    />
                    {query && (
                        <button
                            type="button"
                            class="singer-search-clear"
                            onClick={onClearQuery}
                            aria-label="Clear search"
                        >
                            <Icon name="x" size={16} />
                        </button>
                    )}
                </div>
            </div>

            <CatalogLetterBar
                viewMode={viewMode}
                isSearching={isSearching}
                activeLetter={activeLetter}
                letterCounts={letterCounts}
                onSelectLetter={onSelectLetter}
                activeArtistLetter={activeArtistLetter}
                artistLetterCounts={artistLetterCounts}
                onSelectArtistLetter={onSelectArtistLetter}
            />

            <div class="singer-count-row">
                <div>
                    {countSummary}
                    {activeArtistFilter && (
                        <span class="singer-count-filter">
                            (filtered by ★ {activeArtistFilter})
                        </span>
                    )}
                </div>

                {viewMode === 'artists' && artistGroupsCount > 0 && (
                    <div class="singer-artist-expand-tools">
                        <button
                            type="button"
                            class="singer-text-btn"
                            onClick={onExpandAllArtists}
                        >
                            Expand All
                        </button>
                        <span>•</span>
                        <button
                            type="button"
                            class="singer-text-btn singer-text-btn--dim"
                            onClick={onCollapseAllArtists}
                        >
                            Collapse All
                        </button>
                    </div>
                )}
            </div>
        </div>
    )
}
