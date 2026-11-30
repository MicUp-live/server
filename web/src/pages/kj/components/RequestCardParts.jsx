import { StatusBadge } from '../../../components/ui/Badge.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import { statusFor } from '../../../components/ui/status.js'
import { formatWaitEstimate } from '../../../utils/waitTime.js'

const TURN_SUFFIXES = { 1: 'st', 2: 'nd', 3: 'rd' }

export function getSingerWeight(req, currentEvent) {
    if (currentEvent?.rotation_mode !== 'fair_priority') {
        return 0
    }
    const normalizedSinger = req.singer_name?.trim()?.toLowerCase() || ''
    return currentEvent?.singer_weights?.[normalizedSinger] || 0
}

export function getMoveBounds(req, index, group, activeRequests) {
    if (group) {
        const groupIndex = group.requests.findIndex(r => r.id === req.id)
        return {
            canMoveUp: groupIndex > 0,
            canMoveDown: groupIndex < group.requests.length - 1,
        }
    }
    return {
        canMoveUp: index > 0,
        canMoveDown: index < activeRequests.length - 1,
    }
}

/** Display status for a host row, using the shared vocabulary. */
export function getRowStatus(req, tab, activeRequests = []) {
    if (tab === 'history' || tab === 'staging') return statusFor(req)
    const line = activeRequests.filter(r => r.status === 'accepted')
    return statusFor(req, line.indexOf(req))
}

/** Wait estimate for an active row: songs ahead of it in the queue. */
export function getRowWait(req, activeRequests = []) {
    if (req.status === 'up_next') return 'Now'
    const ahead = activeRequests.indexOf(req)
    if (ahead <= 0) return 'Next'
    return formatWaitEstimate(ahead) || 'Next'
}

function formatTurn(turn) {
    const mod100 = turn % 100
    const suffix = (mod100 >= 11 && mod100 <= 13) ? 'th' : (TURN_SUFFIXES[turn % 10] || 'th')
    return `${turn}${suffix} song`
}

export function SingerCell({ req, tab, singerPerformanceCounts = {}, isFairPriority, singerWeight, onOpenWeightsModal }) {
    const hideTurn = tab === 'history' && (req.status === 'rejected' || req.status === 'cancelled')
    const pastSongsCount = singerPerformanceCounts[req.singer_name?.trim()?.toLowerCase()] || 0
    const turn = req.singer_turn || (pastSongsCount + 1)
    return (
        <div class="kj-cell-singer">
            <span class="kj-row-singer">{req.singer_name}</span>
            <span class="kj-row-meta">
                {!hideTurn && <span class={turn <= 1 ? 'kj-first-song' : ''}>{formatTurn(turn)}</span>}
                {isFairPriority && singerWeight !== 0 && (
                    <button
                        type="button"
                        class="kj-weight-link"
                        onClick={() => onOpenWeightsModal?.(req.singer_name)}
                        title="Private host weight (never shown to singers). Click to adjust."
                    >
                        {singerWeight > 0 ? `VIP +${singerWeight}` : `Weight ${singerWeight}`}
                    </button>
                )}
            </span>
        </div>
    )
}

export function SongCell({ req }) {
    const query = encodeURIComponent(`${req.song_artist || ''} ${req.song_title || ''} karaoke`.trim())
    return (
        <div class="kj-cell-song">
            <span class="kj-row-title">{req.song_title}</span>
            <span class="kj-row-meta">
                {req.song_artist && <span class="kj-row-artist">{req.song_artist}</span>}
                {req.is_write_in && (
                    <>
                        <span class="kj-row-tag">Write-in</span>
                        <a
                            href={`https://www.youtube.com/results?search_query=${query}`}
                            target="_blank"
                            rel="noopener noreferrer"
                            class="kj-row-link"
                            title="Search YouTube for this write-in karaoke track"
                        >
                            Find track <Icon name="external" size={12} />
                        </a>
                    </>
                )}
            </span>
        </div>
    )
}

export function KeyNotesCell({ req, tab }) {
    const declineReason = tab === 'history' && req.status === 'rejected'
        ? (req.decline_reason || req.rejection_reason)
        : null
    const keyLabel = req.key_change > 0 ? `+${req.key_change}♯` : `${req.key_change}♭`
    return (
        <div class="kj-cell-notes">
            {req.key_change !== 0 && req.key_change !== undefined && req.key_change !== null && (
                <span class="kj-row-key">Key {keyLabel}</span>
            )}
            {req.notes && <span class="kj-row-note">“{req.notes}”</span>}
            {declineReason && <span class="kj-row-decline">Declined: {declineReason}</span>}
        </div>
    )
}

export function RowStatus({ status }) {
    if (!status || status.key === 'waiting') return null
    const solid = status.key === 'onstage'
    return <StatusBadge status={status} solid={solid} />
}
