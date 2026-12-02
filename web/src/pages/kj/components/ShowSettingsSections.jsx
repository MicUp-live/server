import { useId } from 'preact/hooks'
import { showToast } from '../../../components/Toast.jsx'
import { Button, Badge, Icon } from '../../../components/ui/index.js'
import { copyText } from '../../../utils/clipboard.js'
import './QueueDialogs.css'

export const DEFAULT_SETTINGS_FORM = {
    name: '',
    venue_name: '',
    join_code: '',
    songbook_id: '',
    rotation_mode: 'round_robin',
    auto_accept: false,
    submission_delay: 0,
    max_active_per_singer: 0,
    allow_key_change: true,
    allow_write_ins: false,
    allow_song_replacement: true,
    recurring: false,
    kiosk_pin: '',
}

export function buildSettingsForm(event) {
    return {
        name: event.name || '',
        venue_name: event.venue_name || '',
        join_code: (event.join_code || '').toUpperCase(),
        songbook_id: event.songbook_id || '',
        rotation_mode: event.rotation_mode || 'round_robin',
        auto_accept: !!event.auto_accept,
        submission_delay: event.submission_delay || 0,
        max_active_per_singer: event.max_active_per_singer || 0,
        allow_key_change: event.allow_key_change !== false,
        allow_write_ins: !!event.allow_write_ins,
        allow_song_replacement: !!event.allow_song_replacement,
        recurring: !!event.recurring,
        kiosk_pin: event.kiosk_pin || '',
    }
}

export function buildSettingsPayload(settingsForm, currentEvent = null) {
    const payload = { ...settingsForm }
    payload.name = (payload.name || '').trim()
    payload.venue_name = (payload.venue_name || '').trim()

    const normalizedJoinCode = (payload.join_code || '').trim().toUpperCase().replace(/[^A-Z0-9]/g, '')
    const currentJoinCode = (currentEvent?.join_code || '').trim().toUpperCase()
    if (normalizedJoinCode && (!currentEvent || normalizedJoinCode !== currentJoinCode)) {
        payload.join_code = normalizedJoinCode
    } else {
        delete payload.join_code
    }

    const trimmedSongbookId = (payload.songbook_id || '').trim()
    const currentSongbookId = (currentEvent?.songbook_id || '').trim()
    if (trimmedSongbookId && (!currentEvent || trimmedSongbookId !== currentSongbookId)) {
        payload.songbook_id = trimmedSongbookId
    } else {
        delete payload.songbook_id
    }

    const trimmedPin = (payload.kiosk_pin || '').trim()
    if (trimmedPin) {
        payload.kiosk_pin = trimmedPin
    } else {
        delete payload.kiosk_pin
    }
    return payload
}

const ROTATION_MODES = [
    {
        value: 'fair_priority',
        title: 'Fair Priority (Smart Weave)',
        icon: 'sliders',
        badge: 'Popular',
        description: 'Least-recently-sung rotation: newcomers weave into the queue after the 3-song stage buffer without starving waiting regulars, with optional private VIP/cooldown singer weights.',
    },
    {
        value: 'round_robin',
        title: 'Rounds of Singers',
        icon: 'refresh',
        badge: null,
        description: 'Discrete rounds: 1 active song per singer in the current round. Subsequent requests wait in reserve rounds, with host-controlled round advancement.',
    },
    {
        value: 'fcfs',
        title: 'First-Come, First-Served (FCFS)',
        icon: 'clock',
        badge: null,
        description: 'Chronological submission order by default. Host reordering and stage locks are preserved.',
    },
]

function RotationModeOption({ mode, selected, onSelect }) {
    return (
        <label class={`kj-dialog-radio-card${selected ? ' is-selected' : ''}`}>
            <input
                type="radio"
                name="settings_rotation_mode"
                value={mode.value}
                checked={selected}
                onChange={() => onSelect(mode.value)}
            />
            <div>
                <div class="kj-dialog-radio-title">
                    <Icon name={mode.icon} size={14} />
                    <span>{mode.title}</span>
                    {mode.badge && <Badge tone="accent">{mode.badge}</Badge>}
                </div>
                <div class="kj-dialog-check-desc">
                    {mode.description}
                </div>
            </div>
        </label>
    )
}

export function RotationModeSection({ rotationMode, onSelectMode }) {
    return (
        <div class="kj-dialog-panel">
            <div class="kj-dialog-panel__title">
                <Icon name="sliders" size={16} />
                Rotation Style / Queue Order
            </div>
            <div class="kj-dialog-panel__sub">
                Controls how singers and songs are ordered in your live queue.
            </div>

            <div class="kj-dialog-stack kj-dialog-stack--xs">
                {ROTATION_MODES.map(mode => (
                    <RotationModeOption
                        key={mode.value}
                        mode={mode}
                        selected={rotationMode === mode.value}
                        onSelect={onSelectMode}
                    />
                ))}
            </div>
            <div class="kj-dialog-panel__note">
                <Icon name="info" size={14} />
                <span>
                    Switching queue modes mid-show preserves your top 3 stage positions (On Stage, On Deck, In the Hole) while seamlessly re-slotting the rest of the queue.
                </span>
            </div>
        </div>
    )
}

const MAX_ACTIVE_PRESETS = [
    { label: '0 (Unlimited)', val: 0 },
    { label: '1 (Standard)', val: 1 },
    { label: '2', val: 2 },
    { label: '3', val: 3 },
    { label: '5', val: 5 },
]

function MaxActivePresetButton({ preset, active, onSelect }) {
    return (
        <button
            type="button"
            class={`kj-preset-btn${active ? ' is-active' : ''}`}
            aria-pressed={active}
            onClick={() => onSelect(preset.val)}
        >
            {preset.label}
        </button>
    )
}

export function MaxActivePerSingerSection({ maxActive, onChangeMaxActive }) {
    const maxActiveId = useId()
    const isUnlimited = maxActive === 0

    return (
        <div class="kj-dialog-panel">
            <div class="kj-dialog-label-row kj-dialog-label-row--mb1">
                <label htmlFor={maxActiveId} class="kj-dialog-panel__title kj-dialog-panel__title--flush">
                    <Icon name="mic" size={15} />
                    Active Requests Limit per Singer
                </label>
                <Badge tone={isUnlimited ? 'success' : 'chorus'}>
                    {isUnlimited ? 'Unlimited' : `Max ${maxActive} Active`}
                </Badge>
            </div>
            <div class="kj-dialog-panel__sub">
                Limits how many songs each singer can have waiting in the active queue at one time. Set to 0 for unlimited.
            </div>

            <div class="kj-weights-add-row kj-weights-add-row--mb2">
                <input
                    id={maxActiveId}
                    type="number"
                    class="kj-dialog-input kj-dialog-input--num"
                    min={0}
                    max={100}
                    value={maxActive}
                    onChange={e => onChangeMaxActive(Math.max(0, Number.parseInt(e.target.value, 10) || 0))}
                />
                <div class="kj-weights-stepper">
                    {MAX_ACTIVE_PRESETS.map(preset => (
                        <MaxActivePresetButton
                            key={preset.val}
                            preset={preset}
                            active={maxActive === preset.val}
                            onSelect={onChangeMaxActive}
                        />
                    ))}
                </div>
            </div>
            <div class="kj-dialog-hint kj-dialog-hint--flush">
                {isUnlimited
                    ? 'Unlimited: Singers can submit as many songs as they want without restriction.'
                    : `Singers can have at most ${maxActive} active song(s) in line. Once sung or marked done, they can request again.`}
            </div>
        </div>
    )
}

function getOpenKJEndpointUrl() {
    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://micup.live'
    return `${origin}/api/v1/openkj`
}

export function OpenKJSyncSection({ openkjKey, rotatingKey, onRotateOpenKJKey }) {
    const endpointUrl = getOpenKJEndpointUrl()

    const handleCopyEndpoint = async () => {
        const ok = await copyText(endpointUrl)
        showToast(ok ? 'Copied OpenKJ Endpoint URL!' : 'Failed to copy URL', ok ? 'success' : 'error')
    }

    const handleCopyKey = async () => {
        if (!openkjKey) return
        const ok = await copyText(openkjKey)
        showToast(ok ? 'Copied Venue Key!' : 'Failed to copy key', ok ? 'success' : 'error')
    }

    return (
        <div class="kj-dialog-panel">
            <div class="kj-dialog-label-row kj-dialog-label-row--mb2">
                <div class="kj-dialog-panel__title kj-dialog-panel__title--flush">
                    <Icon name="link" size={15} />
                    OpenKJ Desktop Software Sync
                </div>
                <Badge tone="chorus">Ready to Connect</Badge>
            </div>
            <div class="kj-dialog-panel__sub">
                Connect the OpenKJ desktop player on your laptop to receive live singer requests and sync catalogs in real-time.
            </div>
            <div class="kj-dialog-stack kj-dialog-stack--xs">
                <div class="kj-openkj-row">
                    <div class="kj-openkj-value">
                        <strong>Remote Endpoint:</strong>{' '}
                        <code>{endpointUrl}</code>
                    </div>
                    <div class="kj-openkj-actions">
                        <Button type="button" variant="secondary" size="sm" onClick={handleCopyEndpoint}>
                            Copy URL
                        </Button>
                    </div>
                </div>
                <div class="kj-openkj-row">
                    <div class="kj-openkj-value kj-dialog-stack kj-dialog-stack--2xs">
                        <span><strong>Venue Key:</strong></span>
                        <code class="kj-openkj-code">{openkjKey || 'No key generated'}</code>
                    </div>
                    <div class="kj-openkj-actions">
                        <Button type="button" variant="secondary" size="sm" onClick={handleCopyKey}>
                            Copy Key
                        </Button>
                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={rotatingKey}
                            onClick={onRotateOpenKJKey}
                        >
                            {rotatingKey ? '...' : 'Rotate'}
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    )
}

export function ShowDangerZone({ currentEvent, onEndShow, onDeleteEvent, deletingEvent }) {
    return (
        <>
            {currentEvent.status !== 'ended' && (
                <div class="kj-modal-row kj-danger-row">
                    <div>
                        <div class="kj-danger-title">
                            End Tonight's Show
                        </div>
                        <div class="kj-danger-desc">
                            Conclude tonight's gig and close the queue.
                        </div>
                    </div>
                    <Button
                        type="button"
                        variant="danger"
                        size="sm"
                        onClick={onEndShow}
                    >
                        End Show
                    </Button>
                </div>
            )}

            <div class="kj-modal-row kj-danger-row">
                <div>
                    <div class="kj-danger-title">Delete Event</div>
                    <div class="kj-danger-desc">Permanently remove this event and its queue history.</div>
                </div>
                <Button type="button" variant="danger" size="sm" onClick={onDeleteEvent} disabled={deletingEvent}>
                    {deletingEvent ? 'Deleting...' : 'Delete Event'}
                </Button>
            </div>
        </>
    )
}
