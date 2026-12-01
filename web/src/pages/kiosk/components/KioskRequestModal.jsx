import { useId } from 'preact/hooks'
import { ShowStatusBanner } from '../../../components/ShowStatusBanner.jsx'
import { getShowStatusInfo } from '../../../utils/showStatus.js'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import '../../../components/SingerDialogs.css'

function formatKioskKeyChange(keyChange) {
    if (keyChange === 0) return 'Standard Key (0)'
    const sign = keyChange > 0 ? `+${keyChange}` : `${keyChange}`
    const unit = Math.abs(keyChange) === 1 ? 'semitone' : 'semitones'
    return `${sign} ${unit}`
}

export function KioskRequestModal({
    song,
    event,
    singerName,
    onSingerNameChange,
    keyChange,
    onKeyChange,
    notes,
    onNotesChange,
    submitting,
    onSubmit,
    onClose,
}) {
    const formId = useId()
    if (!song) return null

    const allowKeyChange = event?.allow_key_change !== false
    const statusInfo = getShowStatusInfo(event)

    return (
        <Sheet
            open
            size="md"
            tone="go"
            title="Request Song"
            labelledBy="kiosk-request-title"
            closeLabel="Close"
            onClose={onClose}
            footer={
                <>
                    <Button type="button" variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button
                        type="submit"
                        form={formId}
                        variant="go"
                        disabled={submitting || !singerName.trim() || statusInfo.isPaused || statusInfo.isEnded}
                    >
                        {submitting ? 'Submitting...' : (statusInfo.isPaused || statusInfo.isEnded) ? statusInfo.submitButtonLabel : 'Send Request'}
                    </Button>
                </>
            }
        >
            <div class="singer-dialog-stack">
                <ShowStatusBanner status={event?.status} compact />

                <div class="singer-song-card">
                    <div class="singer-song-card__title">
                        {song.title || song.label}
                    </div>
                    <div class="singer-song-card__artist">
                        by {song.artist}
                    </div>
                </div>

                <form id={formId} class="singer-dialog-stack" onSubmit={onSubmit}>
                    <div>
                        <label htmlFor="kiosk-singer-name" class="singer-dialog-label">
                            Your Name / Stage Name *
                        </label>
                        <input
                            id="kiosk-singer-name"
                            type="text"
                            class="singer-dialog-input"
                            placeholder="Enter your name"
                            value={singerName}
                            onInput={(e) => onSingerNameChange(e.currentTarget.value)}
                            autoFocus
                            required
                        />
                    </div>

                    {allowKeyChange && (
                        <fieldset class="singer-pitch-fieldset">
                            <legend class="singer-dialog-label">
                                Key / Pitch Change: {formatKioskKeyChange(keyChange)}
                            </legend>
                            <div class="singer-pitch-grid">
                                {[-3, -2, -1, 0, 1, 2, 3].map(k => (
                                    <button
                                        type="button"
                                        key={k}
                                        class={`singer-pitch-btn${keyChange === k ? ` is-selected${k === 0 ? ' is-standard' : ''}` : ''}`}
                                        aria-pressed={keyChange === k}
                                        onClick={() => onKeyChange(k)}
                                    >
                                        {k > 0 ? `+${k}` : k}
                                    </button>
                                ))}
                            </div>
                        </fieldset>
                    )}

                    <div>
                        <label htmlFor="kiosk-notes" class="singer-dialog-label">
                            Note to KJ (Optional)
                        </label>
                        <input
                            id="kiosk-notes"
                            type="text"
                            class="singer-dialog-input singer-dialog-input--sm"
                            placeholder="e.g., Duet with Alex, Birthday!"
                            value={notes}
                            onInput={(e) => onNotesChange(e.currentTarget.value)}
                        />
                    </div>
                </form>
            </div>
        </Sheet>
    )
}
