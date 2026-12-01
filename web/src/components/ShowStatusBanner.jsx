import { getShowStatusInfo } from '../utils/showStatus.js'
import { Icon } from './ui/Icon.jsx'
import { Button } from './ui/Button.jsx'
import './Banner.css'

/**
 * Accessible status banner displayed on singer/kiosk surfaces when a show is
 * paused or ended. Renders nothing when the show is active or unset.
 */
export function ShowStatusBanner({
    status,
    compact = false,
    onJoinAnotherShow,
    class: className = '',
}) {
    const info = getShowStatusInfo(status)
    if (!info.isPaused && !info.isEnded) return null

    const bannerCls = [
        'show-status-banner',
        compact ? 'is-compact' : '',
        info.isPaused ? 'is-paused' : '',
        className,
    ].filter(Boolean).join(' ')

    return (
        <div role="status" aria-live="polite" class={bannerCls}>
            <div class="show-status-banner__copy">
                <Icon
                    name={info.isPaused ? 'pause' : 'info'}
                    size={compact ? 15 : 17}
                    class="show-status-banner__icon"
                />
                <div class="show-status-banner__body">
                    <strong class="show-status-banner__title">{info.bannerTitle}: </strong>
                    <span class="show-status-banner__msg">
                        {compact ? info.compactBannerMessage : info.bannerMessage}
                    </span>
                </div>
            </div>
            {info.isEnded && onJoinAnotherShow && (
                <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={onJoinAnotherShow}
                >
                    Join Another Show
                </Button>
            )}
        </div>
    )
}
