import { countLabel } from '../../../utils/plural.js'
import { useState, useEffect, useId } from 'preact/hooks'
import { Spinner } from '../../../components/Spinner.jsx'
import { filterHostableSongbooks } from '../../../utils/songbookPermissions.js'
import { generateRandomKioskPin } from './KioskPinSection.jsx'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Badge } from '../../../components/ui/Badge.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import './QueueDialogs.css'

function generateRandomCode(prefix = '') {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'
    let code = prefix ? prefix.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 4) : ''
    while (code.length < 6) {
        code += chars.charAt(Math.floor(Math.random() * chars.length))
    }
    return code
}

export function CreateShowModal({
    isOpen,
    onClose,
    songbooks = [],
    onCreateShow,
    creatingShow = false,
    initialSongbookId = '',
}) {
    const formId = useId()
    const venueId = useId()
    const titleInputId = useId()
    const joinCodeId = useId()
    const songbookSelectId = useId()
    const delayId = useId()
    const maxActiveId = useId()

    const hostableSongbooks = filterHostableSongbooks(songbooks)
    const [createForm, setCreateForm] = useState({
        name: '',
        venue_name: '',
        join_code: '',
        songbook_id: initialSongbookId || (hostableSongbooks[0]?.id || ''),
        recurring: false,
        rotation_mode: 'round_robin',
        auto_accept: false,
        submission_delay: 0,
        max_active_per_singer: 0,
        allow_key_change: true,
        allow_write_ins: false,
        kiosk_pin: '',
    })

    useEffect(() => {
        if (isOpen) {
            const validInitial = initialSongbookId && hostableSongbooks.some(s => s.id === initialSongbookId) ? initialSongbookId : ''
            setCreateForm(prev => ({
                ...prev,
                join_code: prev.join_code || generateRandomCode(),
                songbook_id: validInitial || (hostableSongbooks.some(s => s.id === prev.songbook_id) ? prev.songbook_id : (hostableSongbooks[0]?.id || '')),
            }))
        }
    }, [isOpen, songbooks, initialSongbookId])

    if (!isOpen) return null

    const handleSubmit = (e) => {
        e.preventDefault()
        onCreateShow(createForm)
    }

    const selectedSongbook = hostableSongbooks.find(sb => sb.id === createForm.songbook_id)
    const isSelectedUnpublished = selectedSongbook && (
        (selectedSongbook.song_count || 0) === 0 ||
        (!selectedSongbook.catalog_version_id && !selectedSongbook.catalog_version && !selectedSongbook.static_ready)
    )

    return (
        <Sheet
            open
            size="lg"
            title="Create a Karaoke Show"
            subtitle="Host Console"
            labelledBy="create-show-title"
            closeLabel="Close create show modal"
            onClose={onClose}
            footer={
                <>
                    <Button
                        type="button"
                        variant="secondary"
                        onClick={onClose}
                        disabled={creatingShow}
                    >
                        Cancel
                    </Button>
                    <Button
                        type="submit"
                        form={formId}
                        variant="main"
                        disabled={creatingShow}
                    >
                        {creatingShow ? (
                            <Spinner size="sm" label="Creating..." inline />
                        ) : (
                            <>
                                <Icon name="play" size={16} />
                                Launch Show
                            </>
                        )}
                    </Button>
                </>
            }
        >
            <form id={formId} class="kj-dialog-stack" onSubmit={handleSubmit}>
                <div>
                    <label htmlFor={venueId} class="kj-dialog-label">
                        Venue Name <span class="kj-dialog-optional">(optional)</span>
                    </label>
                    <input
                        id={venueId}
                        type="text"
                        class="kj-dialog-input"
                        placeholder="e.g. O'Malley's Irish Pub"
                        value={createForm.venue_name}
                        onInput={e => setCreateForm(prev => ({ ...prev, venue_name: e.target.value }))}
                    />
                </div>

                <div>
                    <label htmlFor={titleInputId} class="kj-dialog-label">
                        Show / Event Title <span class="kj-dialog-required">*</span>
                    </label>
                    <input
                        id={titleInputId}
                        type="text"
                        class="kj-dialog-input"
                        placeholder="e.g. Tuesday Night Live"
                        value={createForm.name}
                        onInput={e => setCreateForm(prev => ({ ...prev, name: e.target.value }))}
                        required
                    />
                </div>

                <div>
                    <div class="kj-dialog-label-row">
                        <label htmlFor={joinCodeId} class="kj-dialog-label">
                            Singer Join Code <span class="kj-dialog-required">*</span>
                        </label>
                        <button
                            type="button"
                            class="kj-dialog-link-btn"
                            onClick={() => setCreateForm(prev => ({ ...prev, join_code: generateRandomCode(prev.venue_name) }))}
                        >
                            <Icon name="shuffle" size={13} />
                            Random Code
                        </button>
                    </div>
                    <input
                        id={joinCodeId}
                        type="text"
                        class="kj-dialog-input kj-dialog-input--mono"
                        placeholder="e.g. OMALLEY"
                        value={createForm.join_code}
                        onInput={e => setCreateForm(prev => ({ ...prev, join_code: e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, '') }))}
                        required
                        maxLength={16}
                    />
                    <div class="kj-dialog-hint">
                        Singers enter this short code at <code>micup.live</code> to request songs.
                    </div>
                </div>

                <div>
                    <label htmlFor={songbookSelectId} class="kj-dialog-label">
                        Master Songbook Library <span class="kj-dialog-required">*</span>
                    </label>
                    <select
                        id={songbookSelectId}
                        class="kj-dialog-input"
                        value={createForm.songbook_id}
                        onChange={e => setCreateForm(prev => ({ ...prev, songbook_id: e.target.value }))}
                        required
                    >
                        {hostableSongbooks.map(sb => (
                            <option key={sb.id} value={sb.id}>{sb.name} ({countLabel(sb.song_count || 0, 'song')})</option>
                        ))}
                    </select>
                    {isSelectedUnpublished && (
                        <div class="kj-dialog-warn">
                            <Icon name="alert" size={16} />
                            <div>
                                <strong>No published catalog:</strong> This songbook has no songs or published static catalog yet. Remember to import and publish songs before singers join!
                            </div>
                        </div>
                    )}
                </div>

                <div class="kj-dialog-panel">
                    <div class="kj-dialog-panel__title">
                        <Icon name="sliders" size={16} />
                        Rotation Style / Queue Order
                    </div>
                    <div class="kj-dialog-panel__sub">
                        Controls how singers and songs are ordered in your live queue.
                    </div>

                    <div class="kj-dialog-stack kj-dialog-stack--xs">
                        <label class={`kj-dialog-radio-card${createForm.rotation_mode === 'fair_priority' ? ' is-selected' : ''}`}>
                            <input
                                type="radio"
                                name="create_rotation_mode"
                                value="fair_priority"
                                checked={createForm.rotation_mode === 'fair_priority'}
                                onChange={() => setCreateForm(prev => ({ ...prev, rotation_mode: 'fair_priority' }))}
                            />
                            <div>
                                <div class="kj-dialog-radio-title">
                                    <span>Fair Priority (Smart Weave)</span>
                                    <Badge tone="accent">Popular</Badge>
                                </div>
                                <div class="kj-dialog-check-desc">
                                    Least-recently-sung rotation: newcomers weave into the queue after the 3-song stage buffer without starving waiting regulars, with optional private VIP/cooldown singer weights.
                                </div>
                            </div>
                        </label>

                        <label class={`kj-dialog-radio-card${createForm.rotation_mode === 'round_robin' ? ' is-selected' : ''}`}>
                            <input
                                type="radio"
                                name="create_rotation_mode"
                                value="round_robin"
                                checked={createForm.rotation_mode === 'round_robin'}
                                onChange={() => setCreateForm(prev => ({ ...prev, rotation_mode: 'round_robin' }))}
                            />
                            <div>
                                <div class="kj-dialog-radio-title">
                                    <Icon name="refresh" size={14} />
                                    <span>Rounds of Singers</span>
                                </div>
                                <div class="kj-dialog-check-desc">
                                    Discrete rounds: 1 active song per singer in the current round. Subsequent requests wait in reserve rounds, with host-controlled round advancement.
                                </div>
                            </div>
                        </label>

                        <label class={`kj-dialog-radio-card${createForm.rotation_mode === 'fcfs' ? ' is-selected' : ''}`}>
                            <input
                                type="radio"
                                name="create_rotation_mode"
                                value="fcfs"
                                checked={createForm.rotation_mode === 'fcfs'}
                                onChange={() => setCreateForm(prev => ({ ...prev, rotation_mode: 'fcfs' }))}
                            />
                            <div>
                                <div class="kj-dialog-radio-title">
                                    <Icon name="clock" size={14} />
                                    <span>First-Come, First-Served (FCFS)</span>
                                </div>
                                <div class="kj-dialog-check-desc">
                                    Chronological submission order by default. Host reordering and stage locks are preserved.
                                </div>
                            </div>
                        </label>
                    </div>

                    <div class="kj-dialog-label kj-dialog-label--micro kj-dialog-label--spaced">
                        Singer Limits &amp; Delay
                    </div>

                    <div class="kj-modal-two-col">
                        <label class="kj-dialog-check-row kj-dialog-check-row--compact">
                            <input
                                type="checkbox"
                                checked={createForm.auto_accept}
                                onChange={e => setCreateForm(prev => ({ ...prev, auto_accept: e.target.checked }))}
                            />
                            <div>
                                <div class="kj-dialog-check-title">Auto-Accept Requests</div>
                                <div class="kj-dialog-check-desc">
                                    {createForm.auto_accept ? 'Direct to live queue' : 'Hold in Staging Inbox'}
                                </div>
                            </div>
                        </label>

                        <div>
                            <label htmlFor={delayId} class="kj-dialog-label">
                                Singer Cooldown Delay
                            </label>
                            <select
                                id={delayId}
                                class="kj-dialog-input kj-dialog-input--surface"
                                value={createForm.submission_delay}
                                onChange={e => setCreateForm(prev => ({ ...prev, submission_delay: Number(e.target.value) }))}
                            >
                                <option value={0}>0s (No delay)</option>
                                <option value={30}>30s</option>
                                <option value={60}>60s (1 min - Recommended)</option>
                                <option value={90}>90s (1.5 min)</option>
                                <option value={120}>120s (2 min)</option>
                                <option value={180}>180s (3 min)</option>
                                <option value={300}>300s (5 min)</option>
                            </select>
                        </div>
                    </div>

                    <div class="kj-dialog-field-gap">
                        <label htmlFor={maxActiveId} class="kj-dialog-label">
                            Active Requests Limit per Singer (0 for unlimited)
                        </label>
                        <select
                            id={maxActiveId}
                            class="kj-dialog-input kj-dialog-input--surface"
                            value={createForm.max_active_per_singer}
                            onChange={e => setCreateForm(prev => ({ ...prev, max_active_per_singer: Number(e.target.value) }))}
                        >
                            <option value={0}>0 (Unlimited - no limit)</option>
                            <option value={1}>1 song in queue (Standard)</option>
                            <option value={2}>2 songs in queue</option>
                            <option value={3}>3 songs in queue</option>
                            <option value={4}>4 songs in queue</option>
                            <option value={5}>5 songs in queue</option>
                            <option value={10}>10 songs in queue</option>
                        </select>
                    </div>
                </div>

                <label htmlFor="create-form-key-change" class="kj-dialog-check-row kj-dialog-check-row--compact">
                    <input
                        type="checkbox"
                        id="create-form-key-change"
                        checked={createForm.allow_key_change}
                        onChange={e => setCreateForm(prev => ({ ...prev, allow_key_change: e.target.checked }))}
                    />
                    <span class="kj-dialog-check-desc">
                        <strong class="kj-dialog-check-title">
                            <Icon name="music" size={14} />
                            Allow Pitch / Key Changes
                        </strong>{' '}
                        (-3♭ to +3♯ semitones)
                    </span>
                </label>

                <label htmlFor="create-form-write-ins" class="kj-dialog-check-row kj-dialog-check-row--compact">
                    <input
                        type="checkbox"
                        id="create-form-write-ins"
                        checked={!!createForm.allow_write_ins}
                        onChange={e => setCreateForm(prev => ({ ...prev, allow_write_ins: e.target.checked }))}
                    />
                    <span class="kj-dialog-check-desc">
                        <strong class="kj-dialog-check-title">
                            <Icon name="edit" size={14} />
                            Allow Write-In Requests
                        </strong>{' '}
                        (let singers request songs not in your book)
                    </span>
                </label>

                <div>
                    <div class="kj-dialog-label-row">
                        <label htmlFor="create-form-kiosk-pin" class="kj-dialog-label">
                            <Icon name="lock" size={14} /> Venue Tablet Kiosk PIN <span class="kj-dialog-optional">(optional)</span>
                        </label>
                        <button
                            type="button"
                            class="kj-dialog-link-btn"
                            onClick={() => setCreateForm(prev => ({ ...prev, kiosk_pin: generateRandomKioskPin() }))}
                        >
                            <Icon name="shuffle" size={13} />
                            Random PIN
                        </button>
                    </div>
                    <input
                        id="create-form-kiosk-pin"
                        name="kiosk_pin"
                        type="text"
                        inputMode="numeric"
                        class="kj-dialog-input kj-dialog-input--pin"
                        minLength={4}
                        maxLength={8}
                        autoCorrect="off"
                        autoCapitalize="none"
                        spellCheck={false}
                        autoComplete="off"
                        enterKeyHint="next"
                        aria-describedby="create-form-kiosk-pin-help"
                        placeholder="Leave blank to auto-generate a 4-digit PIN"
                        value={createForm.kiosk_pin}
                        onInput={e => setCreateForm(prev => ({ ...prev, kiosk_pin: e.currentTarget.value }))}
                    />
                    <div id="create-form-kiosk-pin-help" class="kj-dialog-hint">
                        4–8 digits required to exit Venue Tablet Kiosk mode. You can view or change this anytime in Show Settings.
                    </div>
                </div>

                <label htmlFor="create-form-recurring" class="kj-dialog-check-row kj-dialog-check-row--compact">
                    <input
                        type="checkbox"
                        id="create-form-recurring"
                        checked={createForm.recurring}
                        onChange={e => setCreateForm(prev => ({ ...prev, recurring: e.target.checked }))}
                    />
                    <span class="kj-dialog-check-desc">
                        <strong class="kj-dialog-check-title">Recurring Show</strong>{' '}
                        (e.g. weekly residency — easy to restart for new sessions)
                    </span>
                </label>
            </form>
        </Sheet>
    )
}
