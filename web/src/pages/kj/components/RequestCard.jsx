import { ActionPopover } from '../../../components/ui/ActionPopover.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import {
    KeyNotesCell,
    RowStatus,
    SingerCell,
    SongCell,
    getMoveBounds,
    getRowStatus,
    getRowWait,
    getSingerWeight,
} from './RequestCardParts.jsx'

function ReorderControls({ index, group, canMoveUp, canMoveDown, onMoveRequest }) {
    return (
        <div class="kj-request-reorder">
            <button
                type="button"
                onClick={() => onMoveRequest(index, -1, group)}
                disabled={!canMoveUp}
                class="kj-request-reorder-btn"
                title="Bump Up"
                aria-label="Move request up"
            >
                <Icon name="chevronUp" size={16} />
            </button>
            <span class="kj-row-pos">{index + 1}</span>
            <button
                type="button"
                onClick={() => onMoveRequest(index, 1, group)}
                disabled={!canMoveDown}
                class="kj-request-reorder-btn"
                title="Move Down"
                aria-label="Move request down"
            >
                <Icon name="chevronDown" size={16} />
            </button>
        </div>
    )
}

function MenuItem({ icon, children, onClick, tone, title }) {
    return (
        <button type="button" class={`kj-action-item${tone ? ` kj-action-item-${tone}` : ''}`} onClick={onClick} title={title}>
            <Icon name={icon} size={16} />
            <span>{children}</span>
        </button>
    )
}

function RowMenu({
    req,
    tab,
    isUpNext,
    isFairPriority,
    singerWeight,
    isDeviceBlocked,
    copiedId,
    onCopySongInfo,
    onEditRequest,
    onOpenWeightsModal,
    onToggleBlockDevice,
    onUpdateStatus,
    onDeleteRequest,
}) {
    const isCopied = copiedId === req.id
    const weightText = singerWeight > 0 ? `+${singerWeight}` : singerWeight
    return (
        <ActionPopover
            label={`More actions for ${req.singer_name}`}
            panelTitle={req.singer_name}
            triggerText={<Icon name="more" size={18} />}
            triggerClass="ui-btn ui-btn--ghost ui-btn--sm ui-btn--icon-only kj-more-btn"
        >
            {(close) => (
                <>
                    {tab === 'staging' && (
                        <MenuItem icon="mic" tone="accent" onClick={() => { close(); onUpdateStatus(req, 'up_next') }}>
                            Call to stage now
                        </MenuItem>
                    )}
                    {tab === 'active' && !isUpNext && (
                        <MenuItem icon="check" onClick={() => { close(); onUpdateStatus(req, 'completed') }} title="Mark as sung">
                            Mark as sung
                        </MenuItem>
                    )}
                    {tab === 'active' && isUpNext && (
                        <MenuItem icon="undo" onClick={() => { close(); onUpdateStatus(req, 'accepted') }} title="Return singer to waiting rotation">
                            Return to waiting
                        </MenuItem>
                    )}
                    <MenuItem icon={isCopied ? 'check' : 'copy'} onClick={() => { onCopySongInfo(req); close() }} title="Copy song for your karaoke player">
                        {isCopied ? 'Copied song info' : 'Copy song info'}
                    </MenuItem>
                    {tab !== 'history' && (
                        <MenuItem icon="edit" onClick={() => { close(); onEditRequest?.(req) }} title="Edit request details">
                            Edit request details
                        </MenuItem>
                    )}
                    {isFairPriority && onOpenWeightsModal && (
                        <MenuItem icon="users" onClick={() => { close(); onOpenWeightsModal(req.singer_name) }}>
                            Private singer weight ({weightText})
                        </MenuItem>
                    )}
                    {req.singer_device_id && onToggleBlockDevice && (
                        <MenuItem
                            icon="ban"
                            tone={isDeviceBlocked ? undefined : 'danger'}
                            onClick={() => { close(); onToggleBlockDevice(req) }}
                            title={isDeviceBlocked ? 'Allow this device to submit requests again' : 'Block this device from submitting or editing requests for this show'}
                        >
                            {isDeviceBlocked ? 'Unmute singer device' : 'Mute singer device'}
                        </MenuItem>
                    )}
                    <hr class="kj-action-divider" />
                    <MenuItem icon="trash" tone="danger" onClick={() => { close(); onDeleteRequest(req) }} title="Remove request">
                        Remove request
                    </MenuItem>
                </>
            )}
        </ActionPopover>
    )
}

function RowActions({ req, tab, isUpNext, onUpdateStatus, onDeferRequest }) {
    if (tab === 'staging') {
        return (
            <>
                <Button size="sm" variant="secondary" icon="check" onClick={() => onUpdateStatus(req, 'accepted')} title="Accept request into active rotation">
                    Accept
                </Button>
                <Button size="sm" variant="danger" onClick={() => onUpdateStatus(req, 'rejected')} title="Decline request">
                    Decline
                </Button>
            </>
        )
    }
    if (tab === 'history') {
        // The singer withdrew it; only they can ask again.
        if (req.status === 'cancelled') return null
        return (
            <Button size="sm" variant="secondary" icon="undo" onClick={() => onUpdateStatus(req, 'accepted')}>
                Restore
            </Button>
        )
    }
    if (isUpNext) {
        return (
            <>
                <Button size="sm" variant="secondary" icon="check" onClick={() => onUpdateStatus(req, 'completed')} title="Mark as sung" class="kj-btn-done">
                    Done
                </Button>
                {onDeferRequest && (
                    <Button size="sm" variant="ghost" onClick={() => onDeferRequest(req)} title="Absent singer: bump down 3 spots without marking sung">
                        Defer
                    </Button>
                )}
            </>
        )
    }
    return (
        <>
            <Button size="sm" variant="secondary" icon="mic" onClick={() => onUpdateStatus(req, 'up_next')} title="Call singer to stage">
                Call to Stage
            </Button>
            {onDeferRequest && (
                <Button size="sm" variant="ghost" onClick={() => onDeferRequest(req)} title="Absent singer: bump down 3 spots without marking sung">
                    Defer
                </Button>
            )}
        </>
    )
}

/**
 * One host queue row (staging, active, or history). Rendered as a grid row so
 * it reads as a table on desktop and stacks on narrow screens. Keeps the
 * `kj-request-card` class as a stable hook for vignettes.
 */
export function RequestCard({
    req,
    index,
    group = null,
    tab = 'active',
    activeRequests = [],
    singerPerformanceCounts = {},
    currentEvent,
    copiedId = null,
    onMoveRequest,
    onUpdateStatus,
    onDeferRequest,
    onDeleteRequest,
    onCopySongInfo,
    onEditRequest,
    onOpenWeightsModal,
    onToggleBlockDevice,
    catalogVersions = null,
}) {
    const isUpNext = req.status === 'up_next'
    const isFairPriority = currentEvent?.rotation_mode === 'fair_priority'
    const singerWeight = getSingerWeight(req, currentEvent)
    const isDeviceBlocked = Boolean(
        req.singer_device_id &&
        Array.isArray(currentEvent?.blocked_singer_devices) &&
        currentEvent.blocked_singer_devices.includes(req.singer_device_id)
    )
    const { canMoveUp, canMoveDown } = getMoveBounds(req, index, group, activeRequests)
    const status = getRowStatus(req, tab, activeRequests)

    return (
        <div
            class={`kj-request-card kj-row kj-row--${tab} is-${status.key}`}
            role="row"
            data-testid="host-queue-row"
            data-status={status.key}
            data-request-id={req.id}
        >
            <div class="kj-cell kj-cell-pos" role="cell">
                {tab === 'active' && onMoveRequest ? (
                    <ReorderControls
                        index={index}
                        group={group}
                        canMoveUp={canMoveUp}
                        canMoveDown={canMoveDown}
                        onMoveRequest={onMoveRequest}
                    />
                ) : (
                    <span class="kj-row-pos">{index + 1}</span>
                )}
            </div>
            <div class="kj-cell" role="cell">
                <SingerCell
                    req={req}
                    tab={tab}
                    singerPerformanceCounts={singerPerformanceCounts}
                    isFairPriority={isFairPriority}
                    singerWeight={singerWeight}
                    onOpenWeightsModal={onOpenWeightsModal}
                />
            </div>
            <div class="kj-cell" role="cell"><SongCell req={req} tab={tab} catalogVersions={catalogVersions} /></div>
            <div class="kj-cell" role="cell"><KeyNotesCell req={req} tab={tab} /></div>
            <div class="kj-cell kj-cell-wait" role="cell">
                {tab === 'active' ? getRowWait(req, activeRequests) : ''}
            </div>
            <div class="kj-cell kj-cell-status" role="cell"><RowStatus status={status} /></div>
            <div class="kj-cell kj-request-actions" role="cell">
                <RowActions
                    req={req}
                    tab={tab}
                    isUpNext={isUpNext}
                    onUpdateStatus={onUpdateStatus}
                    onDeferRequest={onDeferRequest}
                />
                <RowMenu
                    req={req}
                    tab={tab}
                    isUpNext={isUpNext}
                    isFairPriority={isFairPriority}
                    singerWeight={singerWeight}
                    isDeviceBlocked={isDeviceBlocked}
                    copiedId={copiedId}
                    onCopySongInfo={onCopySongInfo || (() => {})}
                    onEditRequest={onEditRequest}
                    onOpenWeightsModal={onOpenWeightsModal}
                    onToggleBlockDevice={onToggleBlockDevice}
                    onUpdateStatus={onUpdateStatus}
                    onDeleteRequest={onDeleteRequest || (() => {})}
                />
            </div>
        </div>
    )
}
