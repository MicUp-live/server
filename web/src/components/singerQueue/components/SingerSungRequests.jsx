import { isFavoriteSong, toggleFavoriteSong } from '../../../utils/favoritesStore.js'
import { showToast } from '../../toastState.js'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Button } from '../../ui/Button.jsx'
import { Badge } from '../../ui/Badge.jsx'
import { Icon } from '../../ui/Icon.jsx'
import '../../SingerDialogs.css'

export function SingerSungRequests({
    completedRequests,
    eventStatus,
    onRequestsChange,
    onReRequest,
}) {
    if (!completedRequests || completedRequests.length === 0) return null
    const statusInfo = getShowStatusInfo(eventStatus)

    return (
        <div class="singer-sung-section">
            <div class="singer-sung-heading">
                <Icon name="check" size={14} />
                <span>Songs Sung Tonight ({completedRequests.length})</span>
            </div>
            <div class="singer-dialog-stack singer-dialog-stack--xs">
                {completedRequests.map((req) => {
                    const isFav = isFavoriteSong(req.song_artist, req.song_title)
                    return (
                        <div key={req.id} class="singer-sung-card">
                            <div class="singer-sung-card__left">
                                <button
                                    type="button"
                                    onClick={() => {
                                        const next = toggleFavoriteSong({ artist: req.song_artist, title: req.song_title }, req.key_change)
                                        showToast(next ? `★ Added "${req.song_title}" to Favorites!` : 'Removed from Favorites')
                                        onRequestsChange?.()
                                    }}
                                    class={`singer-sung-fav-btn${isFav ? ' is-fav' : ''}`}
                                    title={isFav ? 'Saved to Favorites' : 'Save to Favorites'}
                                >
                                    {isFav ? '★' : '☆'}
                                </button>
                                <div class="singer-sung-card__copy">
                                    <div class="singer-sung-title">
                                        {req.song_title}
                                    </div>
                                    <div class="singer-sung-meta">
                                        {req.song_artist}
                                        {req.key_change !== 0 && (
                                            <span class="singer-sung-key">
                                                Key: {req.key_change > 0 ? `+${req.key_change}♯` : `${req.key_change}♭`}
                                            </span>
                                        )}
                                    </div>
                                </div>
                            </div>

                            <div class="singer-sung-actions">
                                <Badge tone="success">Sung</Badge>
                                {onReRequest && !statusInfo.isEnded && (
                                    <Button
                                        type="button"
                                        variant="secondary"
                                        size="sm"
                                        aria-disabled={statusInfo.isPaused ? 'true' : undefined}
                                        title={statusInfo.isPaused ? statusInfo.requestBlockedMessage : undefined}
                                        class={statusInfo.isPaused ? 'is-unavailable' : ''}
                                        onClick={() => {
                                            if (statusInfo.isPaused) {
                                                showToast(statusInfo.requestBlockedMessage, 'info')
                                                return
                                            }
                                            onReRequest({
                                                id: req.song_id,
                                                song_id: req.song_id,
                                                title: req.song_title,
                                                label: req.song_title,
                                                artist: req.song_artist,
                                            })
                                        }}
                                    >
                                        <Icon name="refresh" size={14} />
                                        {statusInfo.isPaused ? statusInfo.requestButtonLabel : 'Sing Again'}
                                    </Button>
                                )}
                            </div>
                        </div>
                    )
                })}
            </div>
        </div>
    )
}
