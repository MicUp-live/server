import { useState, useEffect, useLayoutEffect, useCallback, useRef, useId } from 'preact/hooks'
import { ShowDetailsSection } from './ShowDetailsSection.jsx'
import { ShowPolicyToggles } from './ShowPolicyToggles'
import { KioskPinSection } from './KioskPinSection'
import { Spinner } from '../../../components/Spinner.jsx'
import { ErrorBanner } from '../../../components/Banner.jsx'
import { Button, Sheet, Icon } from '../../../components/ui/index.js'
import {
    DEFAULT_SETTINGS_FORM,
    buildSettingsForm,
    buildSettingsPayload,
    RotationModeSection,
    MaxActivePerSingerSection,
    OpenKJSyncSection,
    ShowDangerZone,
} from './ShowSettingsSections.jsx'
import './QueueDialogs.css'

function openAccountSettings(onClose) {
    onClose()
    const btn = document.getElementById('btn-profile-avatar')
    if (btn) btn.click()
}

function validateShowName(value) {
    return (value || '').trim() ? '' : 'Please enter a show title.'
}

function validateShowJoinCode(value, currentEvent) {
    const code = (value || '').trim().toUpperCase()
    const requireJoinCode = Boolean(currentEvent?.join_code)
    if (!code) {
        return requireJoinCode ? 'Please enter a 1–16 character join code.' : ''
    }
    if (!/^[A-Z0-9]{1,16}$/.test(code)) {
        return 'Join code must be 1–16 letters or numbers.'
    }
    return ''
}

export function ShowSettingsModal({
    isOpen,
    onClose,
    currentEvent,
    songbooks = [],
    onSaveSettings,
    savingSettings = false,
    onRotateOpenKJKey,
    rotatingKey = false,
    onUnmuteAllDevices,
    onEndShow,
    onDeleteEvent,
    deletingEvent = false,
}) {
    const formId = useId()
    const cooldownId = useId()
    const [settingsForm, setSettingsForm] = useState(DEFAULT_SETTINGS_FORM)
    const [nameError, setNameError] = useState('')
    const [joinCodeError, setJoinCodeError] = useState('')
    const [confirmEnd, setConfirmEnd] = useState(false)
    const [ending, setEnding] = useState(false)
    const [endError, setEndError] = useState('')
    const endPending = useRef(false)
    const endTrigger = useRef(null)
    const titleEditedRef = useRef(false)
    const joinCodeEditedRef = useRef(false)
    const titleInputRef = useRef(null)
    const joinCodeInputRef = useRef(null)

    const cancelEnd = useCallback(() => {
        if (!endPending.current) setConfirmEnd(false)
    }, [])

    useEffect(() => {
        if (isOpen && currentEvent) {
            setSettingsForm(buildSettingsForm(currentEvent))
            setNameError('')
            setJoinCodeError('')
            titleEditedRef.current = false
            joinCodeEditedRef.current = false
        }
    }, [isOpen, currentEvent?.id])

    useEffect(() => {
        if (!isOpen) setConfirmEnd(false)
    }, [isOpen])

    useLayoutEffect(() => {
        if (!confirmEnd) {
            endTrigger.current?.focus()
            endTrigger.current = null
        }
    }, [confirmEnd])

    if (!isOpen || !currentEvent) return null

    const handleNameInput = (val) => {
        titleEditedRef.current = true
        setSettingsForm(prev => ({ ...prev, name: val }))
        if (nameError && !validateShowName(val)) {
            setNameError('')
        }
    }

    const handleNameBlur = (val = settingsForm.name) => {
        if (titleEditedRef.current) {
            setNameError(validateShowName(val))
        }
    }

    const handleJoinCodeInput = (val) => {
        joinCodeEditedRef.current = true
        const normalized = val.toUpperCase().replace(/[^A-Z0-9]/g, '')
        setSettingsForm(prev => ({ ...prev, join_code: normalized }))
        if (joinCodeError && !validateShowJoinCode(normalized, currentEvent)) {
            setJoinCodeError('')
        }
    }

    const handleJoinCodeBlur = (val = settingsForm.join_code) => {
        if (joinCodeEditedRef.current) {
            setJoinCodeError(validateShowJoinCode(val, currentEvent))
        }
    }

    const handleSubmit = async (e) => {
        e.preventDefault()
        const nextNameErr = validateShowName(settingsForm.name)
        const nextJoinCodeErr = validateShowJoinCode(settingsForm.join_code, currentEvent)
        setNameError(nextNameErr)
        setJoinCodeError(nextJoinCodeErr)
        if (nextNameErr) {
            titleInputRef.current?.focus()
            return
        }
        if (nextJoinCodeErr) {
            joinCodeInputRef.current?.focus()
            return
        }
        const ok = await onSaveSettings(buildSettingsPayload(settingsForm, currentEvent))
        if (ok) {
            onClose()
        }
    }

    const handleEndShow = async () => {
        if (endPending.current) return
        endPending.current = true
        setEnding(true)
        setEndError('')
        try {
            if (await onEndShow()) {
                setConfirmEnd(false)
                onClose()
            } else {
                setEndError('Could not end the show. Try again.')
            }
        } finally {
            endPending.current = false
            setEnding(false)
        }
    }

    const subtitle = `${currentEvent.venue_name ? `${currentEvent.venue_name} — ` : ''}${currentEvent.name}`

    return (
        <>
            <Sheet
                open
                size="lg"
                title="Show Settings"
                subtitle={subtitle}
                labelledBy="settings-modal-title"
                closeLabel="Close show settings"
                class={confirmEnd ? 'kj-sheet-hidden' : ''}
                onClose={() => { if (!confirmEnd) onClose() }}
                footer={
                    <>
                        <Button
                            type="button"
                            variant="secondary"
                            onClick={onClose}
                            disabled={savingSettings}
                        >
                            Cancel
                        </Button>
                        <Button
                            type="submit"
                            form={formId}
                            variant="main"
                            disabled={savingSettings}
                        >
                            {savingSettings ? <Spinner size="sm" label="Saving..." inline /> : 'Save Changes'}
                        </Button>
                    </>
                }
            >
                <form id={formId} class="kj-dialog-stack" onSubmit={handleSubmit} noValidate>
                    <ShowDetailsSection
                        currentEvent={currentEvent}
                        songbooks={songbooks}
                        settingsForm={settingsForm}
                        setSettingsForm={setSettingsForm}
                        nameError={nameError}
                        joinCodeError={joinCodeError}
                        onNameInput={handleNameInput}
                        onNameBlur={handleNameBlur}
                        onJoinCodeInput={handleJoinCodeInput}
                        onJoinCodeBlur={handleJoinCodeBlur}
                        titleInputRef={titleInputRef}
                        joinCodeInputRef={joinCodeInputRef}
                    />

                    <RotationModeSection
                        rotationMode={settingsForm.rotation_mode}
                        onSelectMode={mode => setSettingsForm(prev => ({ ...prev, rotation_mode: mode }))}
                    />

                    <div class="kj-dialog-panel">
                        <label class="kj-dialog-check-row">
                            <input
                                type="checkbox"
                                checked={settingsForm.auto_accept}
                                onChange={e => setSettingsForm(prev => ({ ...prev, auto_accept: e.target.checked }))}
                            />
                            <div>
                                <div class="kj-dialog-check-title">
                                    Auto-Accept Requests
                                </div>
                                <div class="kj-dialog-check-desc">
                                    {settingsForm.auto_accept
                                        ? 'Enabled: Incoming singer requests immediately enter the live rotation.'
                                        : 'Disabled: Incoming singer requests wait in your Staging Inbox until you click "Accept" or "Call to Stage".'}
                                </div>
                            </div>
                        </label>
                    </div>

                    <div class="kj-dialog-panel">
                        <label htmlFor={cooldownId} class="kj-dialog-panel__title">
                            <Icon name="shield" size={16} />
                            Singer Submission Cooldown Delay
                        </label>
                        <div class="kj-dialog-panel__sub">
                            Enforces a wait timer between song submissions from the same singer device to prevent queue flooding.
                        </div>
                        <select
                            id={cooldownId}
                            class="kj-dialog-input kj-dialog-input--surface"
                            value={settingsForm.submission_delay}
                            onChange={e => setSettingsForm(prev => ({ ...prev, submission_delay: Number(e.target.value) }))}
                        >
                            <option value={0}>0 seconds (No cooldown)</option>
                            <option value={30}>30 seconds</option>
                            <option value={60}>60 seconds (1 minute - Recommended)</option>
                            <option value={90}>90 seconds (1.5 minutes)</option>
                            <option value={120}>120 seconds (2 minutes)</option>
                            <option value={180}>180 seconds (3 minutes)</option>
                            <option value={300}>300 seconds (5 minutes)</option>
                        </select>
                    </div>

                    <MaxActivePerSingerSection
                        maxActive={settingsForm.max_active_per_singer}
                        onChangeMaxActive={val => setSettingsForm(prev => ({ ...prev, max_active_per_singer: val }))}
                    />

                    <ShowPolicyToggles settingsForm={settingsForm} setSettingsForm={setSettingsForm} />

                    <KioskPinSection
                        value={settingsForm.kiosk_pin}
                        onChange={pin => setSettingsForm(prev => ({ ...prev, kiosk_pin: pin }))}
                        hasExistingPin={!!currentEvent.kiosk_pin}
                    />

                    {Array.isArray(currentEvent.blocked_singer_devices) && currentEvent.blocked_singer_devices.length > 0 && (
                        <div class="kj-dialog-panel kj-modal-row">
                            <div>
                                <div class="kj-dialog-panel__title">
                                    <Icon name="ban" size={15} />
                                    Muted Singer Devices ({currentEvent.blocked_singer_devices.length})
                                </div>
                                <p class="kj-dialog-panel__sub kj-dialog-panel__sub--flush">
                                    Muted devices cannot submit new requests or replace songs for this show.
                                </p>
                            </div>
                            {onUnmuteAllDevices && (
                                <Button
                                    type="button"
                                    variant="secondary"
                                    size="sm"
                                    onClick={onUnmuteAllDevices}
                                >
                                    Unmute all
                                </Button>
                            )}
                        </div>
                    )}

                    <div class="kj-dialog-panel">
                        <label class="kj-dialog-check-row">
                            <input
                                type="checkbox"
                                checked={settingsForm.recurring}
                                onChange={e => setSettingsForm(prev => ({ ...prev, recurring: e.target.checked }))}
                            />
                            <div>
                                <div class="kj-dialog-check-title">
                                    <Icon name="refresh" size={15} />
                                    Weekly Residency / Recurring Show
                                </div>
                                <div class="kj-dialog-check-desc">
                                    When enabled, this show stays in your event list and can be restarted each week with fresh or cleared queues without changing the join code.
                                </div>
                            </div>
                        </label>
                    </div>

                    <OpenKJSyncSection
                        openkjKey={currentEvent.openkj_key}
                        rotatingKey={rotatingKey}
                        onRotateOpenKJKey={onRotateOpenKJKey}
                    />

                    <div class="kj-dialog-panel kj-modal-row">
                        <div>
                            <div class="kj-dialog-panel__title">
                                <Icon name="key" size={15} />
                                Developer API Keys
                            </div>
                            <p class="kj-dialog-panel__sub kj-dialog-panel__sub--flush">
                                Personal Access Tokens are account-scoped credentials. Manage your keys in <strong>Account Settings</strong>.
                            </p>
                        </div>
                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            onClick={() => openAccountSettings(onClose)}
                        >
                            Account Settings →
                        </Button>
                    </div>

                    <ShowDangerZone
                        currentEvent={currentEvent}
                        onEndShow={event => {
                            endTrigger.current = event.currentTarget
                            setEndError('')
                            setConfirmEnd(true)
                        }}
                        onDeleteEvent={onDeleteEvent}
                        deletingEvent={deletingEvent}
                    />
                </form>
            </Sheet>
            <Sheet
                open={confirmEnd}
                title="End show?"
                labelledBy="end-show-title"
                size="sm"
                tone="danger"
                onClose={cancelEnd}
                footer={
                    <>
                        <Button variant="secondary" onClick={cancelEnd} disabled={ending}>Cancel</Button>
                        <Button variant="destructive" onClick={handleEndShow} disabled={ending}>
                            {ending ? 'Ending show…' : 'End show'}
                        </Button>
                    </>
                }
            >
                <p>Ending “{currentEvent.name}” closes the queue.</p>
                <ErrorBanner message={endError} />
            </Sheet>
        </>
    )
}
