import { formatWaitEstimate } from '../../../utils/waitTime.js'
import { STATUS, statusFor } from '../../ui/status.js'
import { StatusBadge } from '../../ui/Badge.jsx'
import { Icon } from '../../ui/Icon.jsx'
import { sortTicketsByPosition } from '../ticketOrder.js'

function formatKeyChange(keyChange) {
    if (!keyChange) return null
    return keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`
}

function canReplaceRequest(req, isEnded, allowSongReplacement, onReplaceSong) {
    if (isEnded || !allowSongReplacement || !onReplaceSong || !req.edit_token) return false
    return req.status === 'pending' || req.status === 'accepted'
}

/**
 * Ticket state for one of the singer's requests.
 * queueIndex = position in the public queue (on-stage singers included),
 * lineIndex = position among singers not yet on stage.
 */
export function getTicketState(req, queueIndex, lineIndex, isEnded) {
    if (isEnded) return { status: { key: 'ended', label: 'SHOW ENDED', tone: 'error' }, spot: 'Closed', detail: 'Show Ended' }
    if (req.status === 'pending') return { status: STATUS.pending, spot: 'Pending', detail: 'Waiting for the host to approve' }
    if (req.status === 'up_next') return { status: STATUS.onstage, spot: 'Now', detail: 'Head to the stage' }
    if (queueIndex < 0) return { status: STATUS.waiting, spot: 'Queued', detail: 'In rotation' }
    const status = statusFor(req, lineIndex)
    const wait = queueIndex === 0 ? 'Up next' : `${formatWaitEstimate(queueIndex)} wait`
    return { status, spot: `#${queueIndex + 1}`, detail: wait }
}

function Ticket({ req, queueIndex, lineIndex, isEnded, allowSongReplacement, onReplaceSong, onCancelRequest }) {
    const { status, spot, detail } = getTicketState(req, queueIndex, lineIndex, isEnded)
    const keyLabel = formatKeyChange(req.key_change)
    const showSwap = canReplaceRequest(req, isEnded, allowSongReplacement, onReplaceSong)
    const showCancel = !isEnded && req.status === 'pending'
    const inLine = spot.startsWith('#')

    return (
        <article class={`singer-ticket is-${status.key}`} data-testid="singer-ticket" data-status={status.key}>
            <div class="singer-ticket__top">
                <StatusBadge status={status} solid={status.key === 'onstage'} />
                <span class="singer-ticket__detail">{detail}</span>
            </div>
            <div class="singer-ticket__spot" data-testid="singer-ticket-spot">
                {inLine ? (
                    <>
                        <span class="singer-ticket__num">{spot}</span> <span class="singer-ticket__unit">in line</span>
                    </>
                ) : (
                    <span class="singer-ticket__num singer-ticket__num--word">{spot}</span>
                )}
            </div>
            <div class="singer-ticket__song">
                <div class="singer-ticket__title">{req.song_title}</div>
                <div class="singer-ticket__meta">
                    {req.song_artist && <span>{req.song_artist}</span>}
                    {keyLabel && <span class="singer-ticket__key">Key {keyLabel}</span>}
                </div>
            </div>
            {(showSwap || showCancel) && (
                <div class="singer-ticket__actions">
                    {showSwap && (
                        <button
                            type="button"
                            onClick={() => onReplaceSong(req)}
                            class="ui-btn ui-btn--secondary ui-btn--sm"
                            title="Change your song while keeping your spot in line"
                        >
                            <Icon name="refresh" size={16} />
                            <span>Swap song</span>
                        </button>
                    )}
                    {showCancel && (
                        <button
                            type="button"
                            onClick={() => onCancelRequest(req.id)}
                            title="Cancel request"
                            class="ui-btn ui-btn--ghost ui-btn--sm"
                        >
                            <Icon name="x" size={16} />
                            <span>Cancel</span>
                        </button>
                    )}
                </div>
            )}
        </article>
    )
}

export function SingerActiveRequests({
    activeRequests,
    queue,
    eventStatus,
    allowSongReplacement = false,
    onReplaceSong,
    onCancelRequest,
}) {
    if (!activeRequests || activeRequests.length === 0) return null
    const isEnded = eventStatus === 'ended'
    const line = queue.filter(q => q.status !== 'up_next')

    return (
        <section class="singer-section">
            <h4 class="singer-section__label">
                {isEnded ? `Unplayed Requests (${activeRequests.length})` : `Your Requests (${activeRequests.length})`}
            </h4>
            <div class="singer-tickets">
                {sortTicketsByPosition(activeRequests, queue).map((req) => (
                    <Ticket
                        key={req.id}
                        req={req}
                        queueIndex={queue.findIndex(q => q.id === req.id)}
                        lineIndex={line.findIndex(q => q.id === req.id)}
                        isEnded={isEnded}
                        allowSongReplacement={allowSongReplacement}
                        onReplaceSong={onReplaceSong}
                        onCancelRequest={onCancelRequest}
                    />
                ))}
            </div>
        </section>
    )
}
