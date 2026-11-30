const HISTORY_STATUS_BADGES = {
    completed: {
        label: '✓ Completed',
        background: 'var(--color-success-tint)',
        color: 'var(--color-success)',
        border: '1px solid var(--color-success-border)',
    },
    rejected: {
        label: '✗ Declined',
        background: 'var(--color-error-tint)',
        color: 'var(--color-error)',
        border: '1px solid var(--color-error-border)',
    },
}

const DEFAULT_HISTORY_BADGE = {
    label: 'Cancelled',
    background: 'var(--color-surface-alt)',
    color: 'var(--color-text-dim)',
    border: '1px solid var(--color-border)',
}

const POSITION_BADGES = {
    0: {
        label: '🎤 On Stage',
        background: 'var(--color-accent)',
        color: 'var(--color-on-accent)',
    },
    1: {
        label: '👀 On Deck',
        background: 'var(--color-chorus-tint)',
        color: 'var(--color-chorus-light)',
        border: '1px solid var(--color-chorus-border)',
    },
    2: {
        label: '⏳ In the Hole',
        background: 'var(--color-surface-alt)',
        color: 'var(--color-text-muted)',
        border: '1px solid var(--color-border-strong)',
    },
}

const TURN_SUFFIXES = {
    2: 'nd',
    3: 'rd',
}

export function getCardStyle(isUpNext, tab) {
    if (isUpNext) {
        return {
            background: 'var(--color-surface)',
            border: 'var(--border-width) solid var(--color-accent)',
            boxShadow: 'var(--shadow-sticker-accent)',
        }
    }
    if (tab === 'staging') {
        return {
            background: 'var(--color-surface)',
            border: 'var(--border-width) solid var(--color-chorus-border)',
            boxShadow: 'var(--shadow-sticker-sm)',
        }
    }
    return {
        background: 'var(--color-surface)',
        border: 'var(--border-width) solid var(--color-border)',
        boxShadow: 'none',
    }
}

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

function HistoryStatusBadge({ status }) {
    const badge = HISTORY_STATUS_BADGES[status] || DEFAULT_HISTORY_BADGE
    return (
        <span style={{
            fontSize: '0.75rem',
            fontWeight: 'var(--font-bold)',
            background: badge.background,
            color: badge.color,
            border: badge.border,
            padding: '2px 8px',
            borderRadius: 'var(--radius-sm)',
        }}>
            {badge.label}
        </span>
    )
}

function QueuePositionBadge({ isUpNext, tab, req, activeRequests }) {
    if (isUpNext) {
        return (
            <span style={{
                fontSize: '0.7rem',
                fontWeight: 'var(--font-bold)',
                background: 'var(--color-accent)',
                color: 'var(--color-on-accent)',
                padding: '2px 8px',
                borderRadius: 'var(--radius-sm)',
                textTransform: 'uppercase',
                letterSpacing: '0.05em',
            }}>
                🎤 Called to Stage
            </span>
        )
    }

    if (tab !== 'active') {
        return null
    }

    const badge = POSITION_BADGES[activeRequests.indexOf(req)]
    if (!badge) {
        return null
    }

    return (
        <span style={{
            fontSize: '0.7rem',
            fontWeight: 'var(--font-bold)',
            background: badge.background,
            color: badge.color,
            border: badge.border,
            padding: '2px 8px',
            borderRadius: 'var(--radius-sm)',
            textTransform: 'uppercase',
            letterSpacing: '0.05em',
        }}>
            {badge.label}
        </span>
    )
}

function WriteInBadges({ req }) {
    const query = encodeURIComponent(`${req.song_artist || ''} ${req.song_title || ''} karaoke`.trim())
    return (
        <>
            <span style={{
                fontSize: '0.75rem',
                fontWeight: 'var(--font-bold)',
                background: 'var(--color-chorus-tint)',
                color: 'var(--color-chorus-light)',
                border: '1px solid var(--color-chorus-border)',
                padding: '2px 8px',
                borderRadius: 'var(--radius-sm)',
            }}>
                ✍️ Write-In
            </span>
            <a
                href={`https://www.youtube.com/results?search_query=${query}`}
                target="_blank"
                rel="noopener noreferrer"
                style={{
                    fontSize: '0.75rem',
                    fontWeight: 'var(--font-semibold)',
                    background: 'var(--color-error-tint)',
                    color: 'var(--color-error)',
                    border: '1px solid var(--color-error-border)',
                    padding: '2px 8px',
                    borderRadius: 'var(--radius-sm)',
                    textDecoration: 'none',
                }}
                title="Search YouTube for this write-in karaoke track"
            >
                ▶ YouTube
            </a>
        </>
    )
}

function KeyChangeBadge({ keyChange }) {
    const label = keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`
    return (
        <span style={{
            fontSize: '0.75rem',
            fontWeight: 'var(--font-bold)',
            background: 'var(--color-chorus-tint)',
            color: 'var(--color-chorus-light)',
            border: '1px solid var(--color-chorus-border)',
            padding: '2px 8px',
            borderRadius: 'var(--radius-sm)',
        }}>
            Key: {label}
        </span>
    )
}

function SingerTurnBadge({ tab, req, singerPerformanceCounts }) {
    if (tab === 'history' && (req.status === 'rejected' || req.status === 'cancelled')) {
        return null
    }
    const pastSongsCount = singerPerformanceCounts[req.singer_name?.trim()?.toLowerCase()] || 0
    const turn = req.singer_turn || (pastSongsCount + 1)

    if (turn <= 1) {
        return (
            <span style={{
                fontSize: '0.75rem',
                fontWeight: 'var(--font-bold)',
                background: 'var(--color-success-tint)',
                color: 'var(--color-success)',
                border: '1px solid var(--color-success-border)',
                padding: '2px 8px',
                borderRadius: 'var(--radius-sm)',
            }}>
                ✨ 1st song
            </span>
        )
    }

    const suffix = TURN_SUFFIXES[turn] || 'th'
    return (
        <span style={{
            fontSize: '0.75rem',
            fontWeight: 'var(--font-bold)',
            background: 'var(--color-surface-alt)',
            color: 'var(--color-text-muted)',
            border: '1px solid var(--color-border-strong)',
            padding: '2px 8px',
            borderRadius: 'var(--radius-sm)',
        }}>
            🎤 {turn}{suffix} song
        </span>
    )
}

function SingerWeightBadge({ singerWeight, singerName, onOpenWeightsModal }) {
    const isPositive = singerWeight > 0
    return (
        <button
            type="button"
            onClick={() => onOpenWeightsModal?.(singerName)}
            style={{
                fontSize: '0.75rem',
                fontWeight: 'var(--font-bold)',
                background: isPositive ? 'var(--color-success-tint)' : 'var(--color-error-tint)',
                color: isPositive ? 'var(--color-success)' : 'var(--color-error)',
                border: `1px solid ${isPositive ? 'var(--color-success-border)' : 'var(--color-error-border)'}`,
                padding: '2px 8px',
                borderRadius: 'var(--radius-sm)',
                cursor: 'pointer',
            }}
            title="Private host weight (never shown to singers). Click to adjust."
        >
            {isPositive ? `⭐ VIP +${singerWeight}` : `🐢 ${singerWeight}`}
        </button>
    )
}

export function RequestInfo({
    req,
    tab,
    isUpNext,
    activeRequests,
    singerPerformanceCounts,
    isFairPriority,
    singerWeight,
    onOpenWeightsModal,
}) {
    const declineReason = tab === 'history' && req.status === 'rejected'
        ? (req.decline_reason || req.rejection_reason)
        : null

    return (
        <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 'var(--space-2)', flexWrap: 'wrap' }}>
                <span style={{
                    fontSize: 'var(--text-lg)',
                    fontWeight: 'var(--font-bold)',
                    color: 'var(--color-text)',
                }}>
                    {req.singer_name}
                </span>

                {tab === 'history' && <HistoryStatusBadge status={req.status} />}

                <QueuePositionBadge
                    isUpNext={isUpNext}
                    tab={tab}
                    req={req}
                    activeRequests={activeRequests}
                />

                {req.is_write_in && <WriteInBadges req={req} />}

                {req.key_change !== 0 && <KeyChangeBadge keyChange={req.key_change} />}

                <SingerTurnBadge
                    tab={tab}
                    req={req}
                    singerPerformanceCounts={singerPerformanceCounts}
                />

                {isFairPriority && singerWeight !== 0 && (
                    <SingerWeightBadge
                        singerWeight={singerWeight}
                        singerName={req.singer_name}
                        onOpenWeightsModal={onOpenWeightsModal}
                    />
                )}
            </div>

            <div style={{
                fontSize: 'var(--text-base)',
                color: 'var(--color-text)',
                marginTop: '2px',
                fontWeight: 'var(--font-medium)',
            }}>
                {req.song_title} {req.song_artist ? <span style={{ color: 'var(--color-text-muted)', fontWeight: 'normal' }}>— {req.song_artist}</span> : ''}
            </div>

            {req.notes && (
                <div style={{
                    fontSize: 'var(--text-xs)',
                    color: 'var(--color-text-dim)',
                    marginTop: '4px',
                    background: 'var(--color-surface-alt)',
                    padding: '2px 8px',
                    borderRadius: 'var(--radius-sm)',
                    display: 'inline-block',
                }}>
                    💬 "{req.notes}"
                </div>
            )}

            {declineReason && (
                <div style={{
                    fontSize: 'var(--text-xs)',
                    color: 'var(--color-error)',
                    marginTop: '4px',
                    background: 'var(--color-error-tint)',
                    border: '1px solid var(--color-error-border)',
                    padding: '2px 8px',
                    borderRadius: 'var(--radius-sm)',
                    display: 'inline-block',
                }}>
                    Declined: {declineReason}
                </div>
            )}
        </div>
    )
}
