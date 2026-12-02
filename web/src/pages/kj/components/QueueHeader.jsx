import { ActionPopover } from '../../../components/ui/ActionPopover.jsx'
import { Badge } from '../../../components/ui/Badge.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'

const EVENT_STATUS = {
    active: { tone: 'live', label: 'Live' },
    paused: { tone: 'warning', label: 'Paused' },
    ended: { tone: 'error', label: 'Ended' },
}

const STATUS_OPTION_SUFFIX = {
    paused: ' [Paused]',
    ended: ' [Ended]',
}

function formatEventTitle(currentEvent) {
    if (!currentEvent) return 'No Event Selected'
    if (currentEvent.venue_name) return `${currentEvent.venue_name} — ${currentEvent.name}`
    return currentEvent.name
}

function formatEventOptionLabel(ev) {
    const base = ev.venue_name ? `${ev.venue_name} (${ev.join_code})` : `${ev.name} (${ev.join_code})`
    const recurringSuffix = ev.recurring ? ' · weekly' : ''
    const statusSuffix = STATUS_OPTION_SUFFIX[ev.status] || ''
    return `${base}${recurringSuffix}${statusSuffix}`
}

function EventStatusBadge({ currentEvent }) {
    const cfg = currentEvent ? (EVENT_STATUS[currentEvent.status] || EVENT_STATUS.active) : { tone: 'neutral', label: 'No event' }
    return (
        <Badge tone={cfg.tone} data-testid="host-event-status">
            <span class="kj-status-dot" aria-hidden="true" />
            {cfg.label}
        </Badge>
    )
}

function EventSwitcher({ events, selectedEventId, showSwitcherRef, onSelectEventId, onOpenCreateModal }) {
    return (
        <div class="kj-qh-switcher">
            {events.length > 0 && (
                <select
                    ref={showSwitcherRef}
                    aria-label="Select show"
                    value={selectedEventId}
                    onChange={e => onSelectEventId(e.target.value, document.activeElement === e.target)}
                    class="kj-qh-select"
                >
                    {!selectedEventId && <option value="">-- Select Event --</option>}
                    {events.map(ev => (
                        <option key={ev.id} value={ev.id}>
                            {formatEventOptionLabel(ev)}
                        </option>
                    ))}
                </select>
            )}
            <Button variant="ghost" size="sm" icon="plus" onClick={onOpenCreateModal} data-testid="host-new-show">
                New Show
            </Button>
        </div>
    )
}

function EventStatusAction({ status, onUpdateEventStatus, onOpenRestartModal }) {
    if (status === 'active') {
        return (
            <Button
                variant="secondary"
                size="sm"
                icon="pause"
                onClick={() => onUpdateEventStatus('paused')}
                title="Temporarily pause incoming singer requests"
                data-testid="host-pause"
            >
                Pause
            </Button>
        )
    }
    if (status === 'paused') {
        return (
            <Button
                variant="secondary"
                size="sm"
                icon="play"
                onClick={() => onUpdateEventStatus('active')}
                title="Resume accepting singer requests"
                data-testid="host-resume"
            >
                Resume
            </Button>
        )
    }
    return (
        <Button variant="secondary" size="sm" icon="refresh" onClick={onOpenRestartModal} data-testid="host-restart">
            Restart Show
        </Button>
    )
}

function HostToolsMenu({
    currentEvent,
    soundEnabled,
    onToggleSound,
    onCopySingerLink,
    dockMode = false,
    showObsBar = false,
    onToggleObsBar,
    onOpenObsUrls,
}) {
    return (
        <ActionPopover
            label="More show tools"
            panelTitle="Show tools"
            triggerText={<Icon name="more" size={18} />}
            triggerClass="ui-btn ui-btn--ghost ui-btn--sm ui-btn--icon-only kj-more-btn"
        >
            {(close) => (
                <>
                    <div class="kj-action-section-label">Open views</div>
                    {dockMode && (
                        <a href={`/stage/event/${currentEvent.id}`} target="_blank" rel="noopener noreferrer" class="kj-action-item" onClick={close}>
                            <Icon name="tv" size={16} />
                            <span>Stage TV</span>
                        </a>
                    )}
                    <a href={`/kiosk/event/${currentEvent.id}`} target="_blank" rel="noopener noreferrer" class="kj-action-item" onClick={close}>
                        <Icon name="list" size={16} />
                        <span>Venue kiosk</span>
                    </a>
                    <a href={`/e/${currentEvent.join_code}`} target="_blank" rel="noopener noreferrer" class="kj-action-item" onClick={close}>
                        <Icon name="user" size={16} />
                        <span>Singer view</span>
                    </a>
                    <hr class="kj-action-divider" />
                    <button type="button" class="kj-action-item" onClick={() => { close(); onCopySingerLink(currentEvent.join_code) }}>
                        <Icon name="copy" size={16} />
                        <span>Copy singer link</span>
                    </button>
                    <button type="button" class="kj-action-item" onClick={() => { onToggleSound(); close() }}>
                        <Icon name={soundEnabled ? 'bell' : 'bellOff'} size={16} />
                        <span>{soundEnabled ? 'Request chime: on' : 'Request chime: off'}</span>
                    </button>
                    {onOpenObsUrls && (
                        <button type="button" class="kj-action-item" onClick={() => { close(); onOpenObsUrls() }}>
                            <Icon name="link" size={16} />
                            <span>OBS Studio URLs</span>
                        </button>
                    )}
                    {!dockMode && onToggleObsBar && (
                        <button type="button" class="kj-action-item" onClick={() => { onToggleObsBar(); close() }}>
                            <Icon name="sliders" size={16} />
                            <span>{showObsBar ? 'Hide OBS controls' : 'Show OBS controls'}</span>
                        </button>
                    )}
                </>
            )}
        </ActionPopover>
    )
}

function QueueToolbar({
    currentEvent,
    onCopySingerLink,
    onUpdateEventStatus,
    onOpenRestartModal,
    onOpenAnnouncementModal,
    onOpenSettingsModal,
    soundEnabled,
    onToggleSound,
    nextSinger,
    dockMode,
    showObsBar,
    onToggleObsBar,
    onOpenObsUrls,
}) {
    const hasAnnouncement = Boolean(currentEvent.announcement)
    return (
        <div class="kj-qh-toolbar">
            <button
                type="button"
                class="kj-join-chip"
                onClick={() => onCopySingerLink(currentEvent.join_code)}
                title="Copy singer link"
                data-testid="host-join-code"
            >
                <span class="ui-micro">Join</span>
                <span class="kj-join-code">{currentEvent.join_code}</span>
                <Icon name="copy" size={14} />
            </button>

            <div class="kj-qh-tools">
                <EventStatusAction
                    status={currentEvent.status}
                    onUpdateEventStatus={onUpdateEventStatus}
                    onOpenRestartModal={onOpenRestartModal}
                />
                <Button
                    variant="ghost"
                    size="sm"
                    icon="megaphone"
                    onClick={onOpenAnnouncementModal}
                    title="Broadcast Shout-Out Announcement to Stage"
                    class={hasAnnouncement ? 'is-flagged' : ''}
                >
                    Shout Out
                </Button>
                {!dockMode && (
                    <Button
                        variant="ghost"
                        size="sm"
                        icon="tv"
                        href={`/stage/event/${currentEvent.id}`}
                        target="_blank"
                        rel="noopener noreferrer"
                        title="Open the TV stage view for the bar monitor"
                    >
                        Stage TV
                    </Button>
                )}
                <Button
                    variant="ghost"
                    size="sm"
                    icon="settings"
                    onClick={onOpenSettingsModal}
                    title="Queue rules, show details, and residency settings"
                >
                    Settings
                </Button>
                <HostToolsMenu
                    currentEvent={currentEvent}
                    soundEnabled={soundEnabled}
                    onToggleSound={onToggleSound}
                    onCopySingerLink={onCopySingerLink}
                    dockMode={dockMode}
                    showObsBar={showObsBar}
                    onToggleObsBar={onToggleObsBar}
                    onOpenObsUrls={onOpenObsUrls}
                />
            </div>

            {nextSinger && (
                <Button
                    variant="main"
                    size="md"
                    icon="next"
                    onClick={nextSinger.onClick}
                    disabled={nextSinger.disabled}
                    title={nextSinger.title}
                    class="kj-next-singer"
                    data-testid="host-next-singer"
                >
                    Next singer
                </Button>
            )}
        </div>
    )
}

export function QueueHeader({
    currentEvent,
    currentSongbook,
    events = [],
    selectedEventId = '',
    onSelectEventId,
    showSwitcherRef,
    onOpenCreateModal,
    onCopySingerLink,
    onUpdateEventStatus,
    onOpenRestartModal,
    onOpenAnnouncementModal,
    onOpenSettingsModal,
    soundEnabled = true,
    onToggleSound,
    nextSinger,
    dockMode = false,
    showObsBar = false,
    onToggleObsBar,
    onOpenObsUrls,
}) {
    const showSongbook = Boolean(currentSongbook && currentEvent)

    return (
        <header class="kj-queue-header" data-testid="host-queue-header">
            <div class={`kj-qh-top${currentEvent ? '' : ' kj-qh-top-empty'}`}>
                <div class="kj-qh-identity">
                    <div class="kj-qh-badges">
                        <EventStatusBadge currentEvent={currentEvent} />
                        {currentEvent?.recurring && <Badge>Weekly</Badge>}
                        {showSongbook && <span class="kj-qh-songbook">{currentSongbook.name}</span>}
                    </div>
                    <h2 class="kj-qh-title">{formatEventTitle(currentEvent)}</h2>
                </div>

                <EventSwitcher
                    events={events}
                    selectedEventId={selectedEventId}
                    showSwitcherRef={showSwitcherRef}
                    onSelectEventId={onSelectEventId}
                    onOpenCreateModal={onOpenCreateModal}
                />
            </div>

            {currentEvent && (
                <QueueToolbar
                    currentEvent={currentEvent}
                    onCopySingerLink={onCopySingerLink}
                    onUpdateEventStatus={onUpdateEventStatus}
                    onOpenRestartModal={onOpenRestartModal}
                    onOpenAnnouncementModal={onOpenAnnouncementModal}
                    onOpenSettingsModal={onOpenSettingsModal}
                    soundEnabled={soundEnabled}
                    onToggleSound={onToggleSound}
                    nextSinger={nextSinger}
                    dockMode={dockMode}
                    showObsBar={showObsBar}
                    onToggleObsBar={onToggleObsBar}
                    onOpenObsUrls={onOpenObsUrls}
                />
            )}
        </header>
    )
}
