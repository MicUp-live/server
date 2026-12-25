import { useState, useEffect, useRef, useId } from 'preact/hooks'
import { api } from '../api/client'
import { showToast, dismissToast, TOAST_KEYS } from './Toast'
import { user } from '../auth/store'
import { getScreenName } from '../utils/screenNameStore'
import {
    getFavoriteSong,
    toggleFavoriteSong,
    updatePreferredKey,
    isFavoriteSong,
} from '../utils/favoritesStore'
import { SongVersionPicker } from './SongVersionPicker'
import { WriteInSongFields, StageAlertsOptIn } from './WriteInSongFields'
import { ShowStatusBanner } from './ShowStatusBanner'
import { getShowStatusInfo } from '../utils/showStatus'
import { Sheet } from './ui/Sheet.jsx'
import { Button } from './ui/Button.jsx'
import { Icon } from './ui/Icon.jsx'
import { buildSingerDeviceHeaders } from '../utils/singerDeviceToken.js'
import {
    getInitialStageAlerts,
    resolveSongDisplay,
    computeCooldownRemaining,
    resolveActiveEventId,
    validateRequestInputs,
    buildRequestPayload,
    persistSubmissionSideEffects,
    handleSubmitError,
} from './songRequestHelpers'
import {
    renderSubmitButtonContent,
    SongFavoriteBar,
    KeyPitchSelector,
} from './SongRequestParts'
import './SingerDialogs.css'

export function SongRequestModal({
    song,
    songbookId,
    eventId,
    eventStatus,
    eventDelay = 0,
    eventRotationMode,
    allowKeyChange = true,
    isOpen,
    onClose,
    onRequestSubmitted,
    onEventJoined,
    onEventStatusChange,
}) {
    const formId = useId()
    const statusInfo = getShowStatusInfo(eventStatus)
    const singerNameInputRef = useRef(null)
    const [singerName, setSingerName] = useState(() => getScreenName(user.value))
    const [joinCodeInput, setJoinCodeInput] = useState('')
    const [resolvingCode, setResolvingCode] = useState(false)
    const [keyChange, setKeyChange] = useState(0)
    const [selectedVersionId, setSelectedVersionId] = useState('')
    const [writeInTitle, setWriteInTitle] = useState('')
    const [writeInArtist, setWriteInArtist] = useState('')
    const [notes, setNotes] = useState('')
    const [submitting, setSubmitting] = useState(false)
    const [error, setError] = useState('')
    const [isFav, setIsFav] = useState(false)
    const [cooldownRemaining, setCooldownRemaining] = useState(0)
    const [stageAlerts, setStageAlerts] = useState(getInitialStageAlerts)

    useEffect(() => {
        if (!isOpen) return
        setSingerName(prev => (prev?.trim() ? prev : getScreenName(user.value)))
        if (song) singerNameInputRef.current?.focus()
    }, [isOpen, song])

    useEffect(() => {
        if (eventStatus === 'active') setError('')
    }, [eventStatus])

    const isWriteIn = !!song?.is_write_in
    const { titleText, artistText } = resolveSongDisplay({
        song,
        isWriteIn,
        selectedVersionId,
        writeInTitle,
        writeInArtist,
    })

    useEffect(() => {
        if (!isOpen) return
        const checkCooldown = () => setCooldownRemaining(computeCooldownRemaining(eventId, eventDelay))
        checkCooldown()
        const timer = setInterval(checkCooldown, 1000)
        return () => clearInterval(timer)
    }, [isOpen, eventId, eventDelay])

    useEffect(() => {
        if (!song) return
        const fav = getFavoriteSong(song.artist, song.title || song.label)
        setIsFav(!!fav)
        setKeyChange(typeof fav?.preferred_key === 'number' ? fav.preferred_key : 0)
        setNotes('')
        setSelectedVersionId('')
        setWriteInTitle(song.title || song.label || '')
        setWriteInArtist(song.artist || '')
        setError('')
    }, [song])

    useEffect(() => {
        if (!isOpen || !song) return
        const handleFavChanged = () => {
            setIsFav(isFavoriteSong(song.artist, song.title || song.label))
        }
        window.addEventListener('micup_favorites_changed', handleFavChanged)
        return () => window.removeEventListener('micup_favorites_changed', handleFavChanged)
    }, [isOpen, song])

    const handleToggleFavorite = () => {
        const favTitle = song?.title || song?.label || titleText
        const favArtist = song?.artist || artistText
        const next = toggleFavoriteSong({ title: favTitle, artist: favArtist, genre: song.genre }, keyChange)
        setIsFav(next)
        showToast(next ? `★ Added "${favTitle}" to your Favorites!` : `Removed "${favTitle}" from Favorites`)
    }

    const handleKeySelect = (val) => {
        setKeyChange(val)
        if (isFav) {
            updatePreferredKey(song?.artist || artistText, song?.title || song?.label || titleText, val)
        }
    }

    const handleSubmit = async (e) => {
        e.preventDefault()
        if (statusInfo.isPaused || statusInfo.isEnded) {
            setError(statusInfo.requestBlockedMessage)
            return
        }

        const { activeEventId, error: joinError } = await resolveActiveEventId({
            eventId,
            joinCodeInput,
            onEventJoined,
            setResolvingCode,
        })
        if (joinError) {
            setError(joinError)
            return
        }

        const trimmedName = singerName.trim()
        const validationError = validateRequestInputs({ trimmedName, isWriteIn, titleText })
        if (validationError) {
            setError(validationError)
            return
        }

        setSubmitting(true)
        setError('')
        dismissToast(TOAST_KEYS.requestSubmit)
        try {
            const payload = buildRequestPayload({
                isWriteIn,
                selectedVersionId,
                song,
                titleText,
                artistText,
                trimmedName,
                allowKeyChange,
                keyChange,
                notes,
            })
            const created = await api.post(
                `/events/${activeEventId}/requests`,
                payload,
                buildSingerDeviceHeaders(),
            )
            persistSubmissionSideEffects({
                activeEventId,
                created,
                trimmedName,
                isFav,
                song,
                titleText,
                artistText,
                keyChange,
                isWriteIn,
                eventDelay,
                stageAlerts,
            })
            showToast(`Request sent to host: "${titleText}"`, 'success', { key: TOAST_KEYS.requestSubmit })
            onRequestSubmitted?.(created)
            onClose()
        } catch (err) {
            setError(handleSubmitError({
                err,
                activeEventId,
                eventDelay,
                setCooldownRemaining,
                onEventStatusChange,
            }))
        } finally {
            setSubmitting(false)
        }
    }

    const addQuickNote = (noteSnippet) => {
        setNotes(prev => prev ? `${prev}, ${noteSnippet}` : noteSnippet)
    }

    if (!isOpen || !song) return null

    const submitUnavailable = statusInfo.isPaused || statusInfo.isEnded

    return (
        <Sheet
            open
            size="md"
            tone="go"
            eyebrow={<><Icon name="mic" size={14} /><span>Step Up To The Mic</span></>}
            title={isWriteIn ? 'Custom Song Request' : (titleText || 'Song Request')}
            subtitle={isWriteIn ? 'Write-In Song Request' : (artistText ? `by ${artistText}` : undefined)}
            labelledBy="song-request-title"
            closeLabel="Close"
            onClose={onClose}
            footer={
                <>
                    <Button
                        type="button"
                        variant="secondary"
                        onClick={onClose}
                        disabled={submitting}
                    >
                        Cancel
                    </Button>
                    <Button
                        type="submit"
                        form={formId}
                        variant="go"
                        class={submitUnavailable ? 'is-unavailable' : ''}
                        disabled={submitting || resolvingCode || cooldownRemaining > 0 || submitUnavailable}
                    >
                        {renderSubmitButtonContent({ resolvingCode, submitting, statusInfo, cooldownRemaining })}
                    </Button>
                </>
            }
        >
            <form id={formId} class="singer-dialog-stack" onSubmit={handleSubmit}>
                <SongFavoriteBar
                    isWriteIn={isWriteIn}
                    isFav={isFav}
                    keyChange={keyChange}
                    onToggleFavorite={handleToggleFavorite}
                />

                <ShowStatusBanner status={eventStatus} compact />

                {error && !submitUnavailable && (
                    <div role="alert" class="singer-dialog-alert">
                        <Icon name="alert" size={16} />
                        <span>{error}</span>
                    </div>
                )}

                {!eventId && (
                    <div class="singer-dialog-info-box">
                        <div class="singer-dialog-info-box__title">
                            Tonight's Show Code Required
                        </div>
                        <div class="singer-dialog-info-box__sub">
                            A queue requires an active event. Enter tonight's Show Code from your KJ to join:
                        </div>
                        <input
                            type="text"
                            class="singer-dialog-input singer-dialog-input--sm singer-dialog-input--code"
                            placeholder="e.g. OMALLEY"
                            value={joinCodeInput}
                            onInput={e => setJoinCodeInput(e.target.value.toUpperCase())}
                            maxLength={16}
                            required
                        />
                    </div>
                )}

                {isWriteIn && (
                    <WriteInSongFields
                        writeInTitle={writeInTitle}
                        setWriteInTitle={setWriteInTitle}
                        writeInArtist={writeInArtist}
                        setWriteInArtist={setWriteInArtist}
                    />
                )}

                <div>
                    <label htmlFor="request-singer-name" class="singer-dialog-label">
                        Your Screen Name / Stage Name <span class="singer-dialog-required">*</span>
                    </label>
                    <input
                        ref={singerNameInputRef}
                        id="request-singer-name"
                        type="text"
                        class="singer-dialog-input"
                        placeholder="e.g. Jordan or Freddie M."
                        value={singerName}
                        onInput={e => setSingerName(e.target.value)}
                        required
                        maxLength={60}
                    />
                    <span class="singer-dialog-hint singer-dialog-hint--muted">
                        Name shown on the host's live queue and TV stage screen
                    </span>
                </div>

                <KeyPitchSelector
                    allowKeyChange={allowKeyChange}
                    keyChange={keyChange}
                    onSelectKey={handleKeySelect}
                />

                <div>
                    <label htmlFor="request-notes" class="singer-dialog-label">
                        Note to Host <span class="singer-dialog-optional">(optional)</span>
                    </label>
                    <input
                        id="request-notes"
                        type="text"
                        class="singer-dialog-input singer-dialog-input--sm"
                        placeholder="e.g. Duet with Taylor, birthday shoutout..."
                        value={notes}
                        onInput={e => setNotes(e.target.value)}
                        maxLength={200}
                    />
                    <div class="singer-quick-tags">
                        <button type="button" class="singer-quick-tag" onClick={() => addQuickNote('Duet')}>
                            + Duet
                        </button>
                        <button type="button" class="singer-quick-tag" onClick={() => addQuickNote('Birthday girl!')}>
                            + Birthday!
                        </button>
                        <button type="button" class="singer-quick-tag" onClick={() => addQuickNote('1st time singing')}>
                            + 1st Time
                        </button>
                    </div>
                </div>

                <SongVersionPicker
                    versions={song?.versions}
                    selectedVersionId={selectedVersionId}
                    onSelectVersionId={setSelectedVersionId}
                />

                <StageAlertsOptIn stageAlerts={stageAlerts} setStageAlerts={setStageAlerts} />
            </form>
        </Sheet>
    )
}
