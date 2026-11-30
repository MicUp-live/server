import { formatWaitEstimate } from '../../../utils/waitTime.js'

function Stat({ label, value, note }) {
    return (
        <div class="kj-stat">
            <span class="kj-stat-label">{label}</span>
            <span class="kj-stat-value">{value}</span>
            {note && <span class="kj-stat-note">{note}</span>}
        </div>
    )
}

/** Calm inline stats strip shown beside the queue tabs. */
export function QueueStats({
    currentEvent,
    activeCount = 0,
    completedCount = 0,
    totalCount = 0,
    uniqueSingersCount = 0,
    onOpenWeightsModal,
}) {
    const weightedCount = Object.keys(currentEvent?.singer_weights || {}).length
    const waitEstimate = formatWaitEstimate(activeCount)
    const isFair = currentEvent?.rotation_mode === 'fair_priority'
    return (
        <div class="kj-stats-inline" data-testid="host-queue-stats">
            {isFair ? (
                <div class="kj-stat">
                    <span class="kj-stat-label">Mode</span>
                    <span class="kj-stat-value">Fair</span>
                    {onOpenWeightsModal && (
                        <button
                            type="button"
                            onClick={() => onOpenWeightsModal('')}
                            class="kj-stat-link"
                            title="Manage private host-only singer priority weights"
                        >
                            {weightedCount > 0 ? `Weights (${weightedCount})` : 'Weights'}
                        </button>
                    )}
                </div>
            ) : (
                <Stat label="Singers" value={uniqueSingersCount} />
            )}
            <Stat label="In Queue" value={activeCount} note={waitEstimate} />
            <Stat label="Sung" value={completedCount} />
            <Stat label="Total Requests" value={totalCount} />
        </div>
    )
}
