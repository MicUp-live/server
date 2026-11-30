import { Spinner } from '../../Spinner.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { STATUS } from '../../ui/status.js'
import { StatusBadge } from '../../ui/Badge.jsx'

function getOnDeckIndex(queue, isEnded) {
    if (isEnded) return -1
    return queue.findIndex(q => q.status !== 'up_next')
}

function NoEventState({ joinCodeInput, onJoinCodeInput, onJoin, joining }) {
    return (
        <div class="singer-empty">
            <div class="singer-empty__title">A Queue Requires an Event</div>
            <p class="singer-empty__copy">
                No live show is currently active for this songbook. Singer queues only run during an active event session.
            </p>
            <form onSubmit={onJoin} class="singer-join-form">
                <input
                    type="text"
                    placeholder="SHOW CODE"
                    value={joinCodeInput}
                    onInput={e => onJoinCodeInput(e.target.value.toUpperCase())}
                    maxLength={16}
                    required
                    class="singer-join-form__input"
                />
                <button type="submit" class="ui-btn ui-btn--primary ui-btn--sm" disabled={joining}>
                    {joining ? '...' : 'Join'}
                </button>
            </form>
        </div>
    )
}

function RotationList({ queue, isEnded }) {
    const onDeckIndex = getOnDeckIndex(queue, isEnded)
    return (
        <ol class="singer-rotation">
            {queue.map((item, index) => {
                const isOnStage = !isEnded && item.status === 'up_next'
                const isOnDeck = !isEnded && !isOnStage && index === onDeckIndex
                const status = isOnStage ? STATUS.onstage : (isOnDeck ? STATUS.ondeck : null)
                return (
                    <li key={item.id} class={`singer-rotation__row${status ? ` is-${status.key}` : ''}`} data-testid="singer-rotation-row">
                        <span class="singer-rotation__pos">{index + 1}</span>
                        <div class="singer-rotation__body">
                            <span class="singer-rotation__name">{item.singer_name}</span>
                            <span class="singer-rotation__song">
                                {item.song_title}{item.song_artist ? ` — ${item.song_artist}` : ''}
                            </span>
                        </div>
                        {status && <StatusBadge status={status} solid={isOnStage} />}
                    </li>
                )
            })}
        </ol>
    )
}

function RotationContent({ loading, noEvent, queue, statusInfo, joinCodeInput, onJoinCodeInput, onJoin, joining }) {
    if (loading) {
        return <Spinner label="Loading rotation..." />
    }
    if (noEvent) {
        return (
            <NoEventState
                joinCodeInput={joinCodeInput}
                onJoinCodeInput={onJoinCodeInput}
                onJoin={onJoin}
                joining={joining}
            />
        )
    }
    if (queue.length === 0) {
        return (
            <div class="singer-empty">
                <div class="singer-empty__title">{statusInfo.emptyQueueTitle}</div>
                <p class="singer-empty__copy">{statusInfo.emptyQueueSubtitle}</p>
            </div>
        )
    }
    return <RotationList queue={queue} isEnded={statusInfo.isEnded} />
}

export function SingerPublicRotation({
    loading,
    noEvent,
    queue,
    eventStatus,
    joinCodeInput,
    onJoinCodeInput,
    onJoin,
    joining,
}) {
    const statusInfo = getShowStatusInfo(eventStatus)
    const title = statusInfo.isEnded
        ? `Final Rotation (${queue.length} remaining)`
        : `Full Room Rotation (${queue.length} in line)`

    return (
        <section class="singer-section">
            <div class="singer-section__head">
                <h4 class="singer-section__label">{title}</h4>
                <span class="singer-section__hint">{statusInfo.isEnded ? 'Show ended' : 'Updates live'}</span>
            </div>
            <RotationContent
                loading={loading}
                noEvent={noEvent}
                queue={queue}
                statusInfo={statusInfo}
                joinCodeInput={joinCodeInput}
                onJoinCodeInput={onJoinCodeInput}
                onJoin={onJoin}
                joining={joining}
            />
        </section>
    )
}
