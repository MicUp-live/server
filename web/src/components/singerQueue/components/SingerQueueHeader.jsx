import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Icon } from '../../ui/Icon.jsx'

export function SingerQueueHeader({
    displayTitle,
    eventStatus,
    alertsEnabled,
    onToggleAlerts,
    onClose,
}) {
    const statusInfo = getShowStatusInfo(eventStatus)
    const canAlert = !statusInfo.isEnded && typeof window !== 'undefined' && 'Notification' in window

    return (
        <>
            <div class="modal-drag-handle" aria-hidden="true"></div>
            <header class={`singer-drawer__header${statusInfo.isEnded ? ' is-ended' : ''}${statusInfo.isPaused ? ' is-paused' : ''}`}>
                <div class="singer-drawer__titles">
                    <div class="ui-micro singer-drawer__status">
                        <span class="singer-drawer__dot" aria-hidden="true" />
                        {statusInfo.queueHeaderLabel}
                    </div>
                    <h3 id="singer-queue-title" class="singer-drawer__title">{displayTitle}</h3>
                </div>
                <div class="singer-drawer__tools">
                    {canAlert && (
                        <button
                            type="button"
                            onClick={onToggleAlerts}
                            class={`ui-btn ui-btn--ghost ui-btn--sm ui-btn--icon-only${alertsEnabled ? ' is-on' : ''}`}
                            title={alertsEnabled ? 'Click to turn off stage alerts' : 'Click to enable stage alerts'}
                            aria-label={alertsEnabled ? 'Stage alerts on' : 'Stage alerts off'}
                            aria-pressed={alertsEnabled ? 'true' : 'false'}
                        >
                            <Icon name={alertsEnabled ? 'bell' : 'bellOff'} size={18} />
                        </button>
                    )}
                    <button type="button" onClick={onClose} aria-label="Close" class="ui-btn ui-btn--ghost ui-btn--md ui-btn--icon-only">
                        <Icon name="x" size={22} />
                    </button>
                </div>
            </header>
        </>
    )
}
