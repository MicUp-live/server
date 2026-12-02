import { BrandIcon } from '../../../components/BrandIcon.jsx'
import { ShowStatusBanner } from '../../../components/ShowStatusBanner.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../Kiosk.css'

export function KioskHeader({ event, onOpenExitModal }) {
    const statusInfo = getShowStatusInfo(event)

    return (
        <header class="kiosk-header">
            <div class="kiosk-header__bar">
                <div class="kiosk-header__brand">
                    <BrandIcon size={32} />
                    <div>
                        <h2 class="kiosk-header__title">
                            {event?.venue_name ? `${event.venue_name} — ${event.name}` : (event?.name || 'Karaoke Kiosk')}
                        </h2>
                        <span class={`kiosk-header__sub${statusInfo.isPaused ? ' is-paused' : statusInfo.isEnded ? ' is-ended' : ''}`}>
                            {(statusInfo.isPaused || statusInfo.isEnded) ? statusInfo.badgeLabel : 'Touch to search and request songs'}
                        </span>
                    </div>
                </div>

                <div class="kiosk-header__right">
                    <div class="kiosk-header__code">
                        CODE: {event?.join_code}
                    </div>
                    <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        class="kiosk-header__exit"
                        onClick={onOpenExitModal}
                        title="Host Exit Kiosk"
                    >
                        <Icon name="lock" size={14} />
                        Exit
                    </Button>
                </div>
            </div>

            {event?.announcement && !statusInfo.isEnded && (
                <div class="kiosk-ticker">
                    <Icon name="megaphone" size={16} class="kiosk-ticker__icon" />
                    <span>{event.announcement}</span>
                </div>
            )}

            <ShowStatusBanner
                status={event?.status}
                class="is-kiosk"
            />
        </header>
    )
}
