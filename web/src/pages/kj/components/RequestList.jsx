import { Spinner } from '../../../components/Spinner.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Card, MicroLabel } from '../../../components/ui/Card.jsx'
import { RequestCard } from './RequestCard.jsx'

function getEmptyQueueContent(tab, autoAccept) {
    if (tab === 'staging') {
        return {
            title: 'Staging inbox is empty',
            description: autoAccept
                ? 'Auto-Accept is ON: incoming singer requests automatically enter the active queue.'
                : 'Incoming singer requests will appear here for review before entering queue.',
        }
    }
    if (tab === 'active') {
        return {
            title: 'No active requests in queue',
            description: 'Singers can request songs from your digital songbook URL or QR code.',
        }
    }
    return {
        title: 'No history yet',
        description: 'Songs marked as completed will appear here.',
    }
}

function LoadErrorState({ loadError, loading, onRetry }) {
    return (
        <Card tone="error" pad="lg" class="kj-state-card" role="alert">
            <MicroLabel>Lookup error</MicroLabel>
            <h3 class="kj-state-title">Failed to Load Host Data</h3>
            <p class="kj-state-copy">{loadError}. Please check your connection and try again.</p>
            {onRetry && (
                <Button variant="secondary" icon="refresh" onClick={onRetry} disabled={loading}>
                    {loading ? 'Retrying...' : 'Retry'}
                </Button>
            )}
        </Card>
    )
}

function NoEventState({ events, onLaunchShow, onSelectEventId }) {
    const firstEvent = events[0]
    const firstEventLabel = firstEvent ? (firstEvent.venue_name || firstEvent.name) : ''

    return (
        <Card pad="lg" class="kj-state-card">
            <MicroLabel>No show selected</MicroLabel>
            <h3 class="kj-state-title">Start a show to open the queue</h3>
            <p class="kj-state-copy">
                Songbooks hold your catalog. Singer requests, the live queue, and the Stage TV belong to a show.
                Create a new show or pick an existing one.
            </p>
            <div class="kj-state-actions">
                <Button variant="primary" icon="plus" onClick={onLaunchShow}>
                    Launch Tonight's Show
                </Button>
                {firstEvent && (
                    <Button variant="secondary" onClick={() => onSelectEventId(firstEvent.id)}>
                        Select {`${firstEventLabel} (${firstEvent.join_code})`}
                    </Button>
                )}
            </div>
        </Card>
    )
}

function QueueTabs({ tab, setTab, stagingCount, activeCount, historyCount, aside }) {
    const items = [
        { id: 'staging', label: `Staging (${stagingCount})`, flag: stagingCount > 0 },
        { id: 'active', label: `Queue (${activeCount})` },
        { id: 'history', label: `History (${historyCount})` },
    ]
    return (
        <div class="kj-tabs-row">
            <div class="ui-tabs kj-queue-tabs" role="tablist" aria-label="Queue sections">
                {items.map(item => (
                    <button
                        key={item.id}
                        type="button"
                        role="tab"
                        aria-selected={tab === item.id ? 'true' : 'false'}
                        onClick={() => setTab(item.id)}
                        class={`ui-tab kj-queue-tab${tab === item.id ? ' is-active' : ''}`}
                        data-testid={`host-tab-${item.id}`}
                    >
                        <span>{item.label}</span>
                        {item.flag && <span class="kj-tab-flag" aria-label="new requests" />}
                    </button>
                ))}
            </div>
            {aside}
        </div>
    )
}

function EmptyQueueState({ tab, autoAccept }) {
    const { title, description } = getEmptyQueueContent(tab, autoAccept)
    return (
        <div class="kj-empty" data-testid={`host-empty-${tab}`}>
            <h3 class="kj-state-title">{title}</h3>
            <p class="kj-state-copy">{description}</p>
        </div>
    )
}

const COLUMNS = ['#', 'Singer', 'Song', 'Key / notes', 'Wait', 'Status', '']

function QueueContent({ loading, displayedRequests, tab, currentEvent, ...cardProps }) {
    if (loading) {
        return <Spinner label="Loading queue..." />
    }
    if (displayedRequests.length === 0) {
        return <EmptyQueueState tab={tab} autoAccept={Boolean(currentEvent?.auto_accept)} />
    }
    return (
        <div class={`kj-table kj-table--${tab}`} role="table" aria-label="Song requests" data-testid="host-queue-table">
            <div class="kj-row kj-row--head" role="row">
                {COLUMNS.map((label, i) => (
                    <div key={i} class="kj-cell" role="columnheader">{label}</div>
                ))}
            </div>
            {displayedRequests.map((req, index) => (
                <RequestCard
                    key={req.id}
                    req={req}
                    index={index}
                    tab={tab}
                    currentEvent={currentEvent}
                    {...cardProps}
                />
            ))}
        </div>
    )
}

export function RequestList({
    tab = 'active',
    setTab,
    loading = false,
    loadError = null,
    onRetry,
    currentEvent,
    stagingRequests = [],
    activeRequests = [],
    historyRequests = [],
    singerPerformanceCounts = {},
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
    onLaunchShow,
    onSelectEventId,
    events = [],
    tabsAside = null,
}) {
    if (loadError) {
        return <LoadErrorState loadError={loadError} loading={loading} onRetry={onRetry} />
    }

    if (!currentEvent && !loading) {
        return (
            <NoEventState
                events={events}
                onLaunchShow={onLaunchShow}
                onSelectEventId={onSelectEventId}
            />
        )
    }

    const tabRequests = {
        staging: stagingRequests,
        active: activeRequests,
    }
    const displayedRequests = tabRequests[tab] ?? historyRequests

    return (
        <section class="kj-queue-section">
            <QueueTabs
                tab={tab}
                setTab={setTab}
                stagingCount={stagingRequests.length}
                activeCount={activeRequests.length}
                historyCount={historyRequests.length}
                aside={tabsAside}
            />
            <QueueContent
                loading={loading}
                displayedRequests={displayedRequests}
                tab={tab}
                currentEvent={currentEvent}
                activeRequests={activeRequests}
                singerPerformanceCounts={singerPerformanceCounts}
                copiedId={copiedId}
                onMoveRequest={onMoveRequest}
                onUpdateStatus={onUpdateStatus}
                onDeferRequest={onDeferRequest}
                onDeleteRequest={onDeleteRequest}
                onCopySongInfo={onCopySongInfo}
                onEditRequest={onEditRequest}
                onOpenWeightsModal={onOpenWeightsModal}
                onToggleBlockDevice={onToggleBlockDevice}
                catalogVersions={catalogVersions}
            />
        </section>
    )
}
