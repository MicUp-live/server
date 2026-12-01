import { countLabel } from '../../../utils/plural.js'
import { ShowStatusBanner } from '../../../components/ShowStatusBanner.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../SingerCatalog.css'

function getQueueButtonLabel(statusInfo, myActiveStatus, queueCount) {
    if (statusInfo.isEnded) return 'Show Recap'
    if (myActiveStatus) return myActiveStatus
    return statusInfo.isPaused ? `Queue (${queueCount}) • Paused` : `Live Queue (${queueCount})`
}

function getQueueButtonVariantClass(isEnded, isCalledUp, isPaused) {
    if (isEnded) return 'singer-show-btn--ended'
    if (isCalledUp) return 'singer-show-btn--called'
    if (isPaused) return 'singer-show-btn--paused'
    return 'singer-show-btn--live'
}

function ShoutOutBanner({ announcement, isEnded }) {
    if (!announcement || isEnded) return null

    return (
        <div class="singer-shoutout">
            <Icon name="megaphone" size={18} class="singer-shoutout__icon" />
            <div>
                <strong class="singer-shoutout__label">Host Shout-Out: </strong>
                <span>{announcement}</span>
            </div>
        </div>
    )
}

function ShowStatusBadge({ statusInfo }) {
    if (!statusInfo.isPaused && !statusInfo.isEnded) return null

    return (
        <span class={`singer-status-badge${statusInfo.isPaused ? ' is-paused' : ''}`}>
            {statusInfo.badgeLabel}
        </span>
    )
}

function ShowActionButton({ event, statusInfo, isCalledUp, queueButtonLabel, onOpenQueue, onOpenJoinPrompt }) {
    if (!event) {
        return (
            <button
                type="button"
                onClick={onOpenJoinPrompt}
                class="btn btn-secondary btn-sm singer-show-btn singer-show-btn--join"
            >
                Enter Show Code
            </button>
        )
    }

    const variantClass = getQueueButtonVariantClass(statusInfo.isEnded, isCalledUp, statusInfo.isPaused)
    const showLed = !statusInfo.isEnded && !statusInfo.isPaused && !isCalledUp

    return (
        <button
            type="button"
            onClick={onOpenQueue}
            class={`btn btn-secondary btn-sm singer-show-btn ${variantClass}`}
            data-testid="singer-queue-button"
            data-called={isCalledUp ? 'true' : undefined}
        >
            {showLed && <span class="live-led" aria-hidden="true" />}
            {queueButtonLabel}
        </button>
    )
}

function ViewModeTab({
    label,
    count,
    isActive,
    isFavorites = false,
    onClick,
}) {
    const cls = [
        'singer-view-tab',
        isFavorites ? 'singer-view-tab--fav' : '',
        isActive ? 'is-active' : '',
    ].filter(Boolean).join(' ')

    return (
        <button type="button" onClick={onClick} class={cls}>
            <span>{label}</span>
            {count !== null && count !== undefined && (
                <span class="singer-view-tab__count">({count})</span>
            )}
        </button>
    )
}

function ViewModeSwitcher({ viewMode, setViewMode, totalSongs, uniqueArtistsCount, totalFavoritesCount }) {
    const artistCount = uniqueArtistsCount !== null ? uniqueArtistsCount : null
    const favoritesCount = totalFavoritesCount > 0 ? totalFavoritesCount : null

    return (
        <div class="singer-view-tabs">
            <ViewModeTab
                label="Songs"
                count={totalSongs}
                isActive={viewMode === 'songs'}
                onClick={() => setViewMode('songs')}
            />
            <ViewModeTab
                label="By Artist"
                count={artistCount}
                isActive={viewMode === 'artists'}
                onClick={() => setViewMode('artists')}
            />
            <ViewModeTab
                label="★ Favorites"
                count={favoritesCount}
                isFavorites
                isActive={viewMode === 'favorites'}
                onClick={() => setViewMode('favorites')}
            />
        </div>
    )
}

export function SingerHeader({
    event,
    songbook,
    totalSongs = 0,
    uniqueArtistsCount = 0,
    totalFavoritesCount = 0,
    viewMode = 'songs',
    setViewMode,
    code,
    myActiveStatus = null,
    queueCount = 0,
    onOpenQueue,
    onOpenJoinPrompt,
}) {
    const statusInfo = getShowStatusInfo(event)
    const isCalledUp = !statusInfo.isEnded && Boolean(myActiveStatus?.startsWith('ON STAGE'))
    const queueButtonLabel = getQueueButtonLabel(statusInfo, myActiveStatus, queueCount)
    const title = event?.name || songbook?.name
    const songsLocationLabel = event && !statusInfo.isEnded ? 'in the book' : 'in catalog'

    return (
        <div class="public-book-pinned">
            <ShoutOutBanner announcement={event?.announcement} isEnded={statusInfo.isEnded} />

            <div class="singer-header-top">
                <div>
                    <div class="singer-header-title-row">
                        <h2 class="singer-header-title">{title}</h2>
                        <ShowStatusBadge statusInfo={statusInfo} />
                    </div>
                    <div class="singer-header-meta">
                        <span>{countLabel(totalSongs, 'song')} {songsLocationLabel}</span>
                        {event?.venue_name && <span>• @ {event.venue_name}</span>}
                        <ShowActionButton
                            event={event}
                            statusInfo={statusInfo}
                            isCalledUp={isCalledUp}
                            queueButtonLabel={queueButtonLabel}
                            onOpenQueue={onOpenQueue}
                            onOpenJoinPrompt={onOpenJoinPrompt}
                        />
                    </div>
                </div>
            </div>

            <ShowStatusBanner
                status={event?.status}
                onJoinAnotherShow={onOpenJoinPrompt}
            />

            <ViewModeSwitcher
                viewMode={viewMode}
                setViewMode={setViewMode}
                totalSongs={totalSongs}
                uniqueArtistsCount={uniqueArtistsCount}
                totalFavoritesCount={totalFavoritesCount}
            />
        </div>
    )
}
