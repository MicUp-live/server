import { useState, useEffect, useId } from 'preact/hooks'
import { Sheet } from '../../ui/Sheet.jsx'
import { Button } from '../../ui/Button.jsx'
import { Icon } from '../../ui/Icon.jsx'
import '../../SingerDialogs.css'

const KEY_OPTIONS = [
    { value: -3, label: '-3 ♭' },
    { value: -2, label: '-2 ♭' },
    { value: -1, label: '-1 ♭' },
    { value: 0, label: 'Standard' },
    { value: 1, label: '+1 ♯' },
    { value: 2, label: '+2 ♯' },
    { value: 3, label: '+3 ♯' },
]

export function ReplaceSongModal({
    request,
    allowKeyChange = true,
    allowWriteIns = false,
    onClose,
    onSubmit,
}) {
    const formId = useId()
    const [songTitle, setSongTitle] = useState('')
    const [songArtist, setSongArtist] = useState('')
    const [keyChange, setKeyChange] = useState(0)
    const [notes, setNotes] = useState('')
    const [saving, setSaving] = useState(false)
    const [error, setError] = useState('')

    useEffect(() => {
        if (!request) return
        setSongTitle(request.song_title || '')
        setSongArtist(request.song_artist || '')
        setKeyChange(typeof request.key_change === 'number' ? request.key_change : 0)
        setNotes(request.notes || '')
        setError('')
    }, [request])

    if (!request) return null

    const canEditTitleArtist = allowWriteIns || !!request.is_write_in

    const handleSubmit = async (e) => {
        e.preventDefault()
        const trimmedTitle = songTitle.trim()
        const trimmedArtist = songArtist.trim()
        if (!trimmedTitle) {
            setError('Please enter a song title.')
            return
        }
        const songChanged = trimmedTitle !== (request.song_title || '') || trimmedArtist !== (request.song_artist || '')
        setSaving(true)
        setError('')
        const res = await onSubmit(request.id, {
            song_id: songChanged ? '' : (request.song_id || ''),
            song_title: trimmedTitle,
            song_artist: trimmedArtist,
            key_change: allowKeyChange ? keyChange : 0,
            notes: notes.trim(),
            is_write_in: songChanged ? true : !!request.is_write_in,
        })
        setSaving(false)
        if (res?.ok) {
            onClose()
        } else {
            setError(res?.error || 'Could not update song.')
        }
    }

    return (
        <Sheet
            open
            size="sm"
            tone="go"
            title="Change Your Song"
            subtitle="Your place in the rotation stays the same."
            labelledBy="replace-song-modal-title"
            closeLabel="Close song replacement modal"
            onClose={onClose}
            footer={
                <>
                    <Button type="button" variant="secondary" size="sm" onClick={onClose} disabled={saving}>
                        Cancel
                    </Button>
                    <Button type="submit" form={formId} variant="go" size="sm" disabled={saving}>
                        {saving ? 'Saving...' : 'Save Song Change'}
                    </Button>
                </>
            }
        >
            <form id={formId} class="singer-dialog-stack singer-dialog-stack--sm" onSubmit={handleSubmit}>
                {error && (
                    <div role="alert" class="singer-dialog-alert singer-dialog-alert--compact">
                        <Icon name="alert" size={14} />
                        <span>{error}</span>
                    </div>
                )}

                <div>
                    <label htmlFor="replace-song-title-input" class="singer-dialog-label singer-dialog-label--compact">
                        Song Title
                    </label>
                    <input
                        id="replace-song-title-input"
                        type="text"
                        class="singer-dialog-input singer-dialog-input--sm"
                        value={songTitle}
                        onInput={e => setSongTitle(e.target.value)}
                        maxLength={150}
                        required
                        disabled={!canEditTitleArtist}
                        placeholder="Enter new song title"
                    />
                </div>

                <div>
                    <label htmlFor="replace-song-artist-input" class="singer-dialog-label singer-dialog-label--compact">
                        Artist
                    </label>
                    <input
                        id="replace-song-artist-input"
                        type="text"
                        class="singer-dialog-input singer-dialog-input--sm"
                        value={songArtist}
                        onInput={e => setSongArtist(e.target.value)}
                        maxLength={150}
                        disabled={!canEditTitleArtist}
                        placeholder="Enter artist name"
                    />
                    {!canEditTitleArtist && (
                        <div class="singer-dialog-hint">
                            Custom write-ins are disabled for this show; you can update your pitch or notes here.
                        </div>
                    )}
                </div>

                {allowKeyChange && (
                    <fieldset class="singer-pitch-fieldset">
                        <legend class="singer-pitch-legend">
                            Pitch / Key
                        </legend>
                        <div class="singer-pitch-wrap">
                            {KEY_OPTIONS.map(opt => (
                                <button
                                    key={opt.value}
                                    type="button"
                                    onClick={() => setKeyChange(opt.value)}
                                    class={`singer-pitch-btn singer-pitch-btn--compact${keyChange === opt.value ? ` is-selected${opt.value === 0 ? ' is-standard' : ''}` : ''}`}
                                    aria-pressed={keyChange === opt.value}
                                >
                                    {opt.label}
                                </button>
                            ))}
                        </div>
                    </fieldset>
                )}

                <div>
                    <label htmlFor="replace-song-notes-input" class="singer-dialog-label singer-dialog-label--compact">
                        Notes for Host (Optional)
                    </label>
                    <input
                        id="replace-song-notes-input"
                        type="text"
                        class="singer-dialog-input singer-dialog-input--sm"
                        value={notes}
                        onInput={e => setNotes(e.target.value)}
                        maxLength={300}
                        placeholder="Any notes for the KJ"
                    />
                </div>
            </form>
        </Sheet>
    )
}
