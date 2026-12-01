import { useState, useEffect, useId } from 'preact/hooks'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import './QueueDialogs.css'

const QUICK_KEY_OFFSETS = [-3, -2, -1, 0, 1, 2, 3]

export function EditRequestModal({
    targetRequest,
    onClose,
    onConfirmEdit,
    editingInProgress = false,
}) {
    const formId = useId()
    const singerId = useId()
    const titleId = useId()
    const artistId = useId()
    const notesId = useId()

    const [singerName, setSingerName] = useState('')
    const [songTitle, setSongTitle] = useState('')
    const [songArtist, setSongArtist] = useState('')
    const [keyChange, setKeyChange] = useState(0)
    const [notes, setNotes] = useState('')

    useEffect(() => {
        if (targetRequest) {
            setSingerName(targetRequest.singer_name || '')
            setSongTitle(targetRequest.song_title || '')
            setSongArtist(targetRequest.song_artist || '')
            setKeyChange(Number.isInteger(targetRequest.key_change) ? targetRequest.key_change : 0)
            setNotes(targetRequest.notes || '')
        }
    }, [targetRequest])

    if (!targetRequest) return null

    const handleSave = async (e) => {
        e?.preventDefault?.()
        if (!singerName.trim() || !songTitle.trim()) return

        const success = await onConfirmEdit(targetRequest, {
            singer_name: singerName.trim(),
            song_title: songTitle.trim(),
            song_artist: songArtist.trim(),
            key_change: keyChange,
            notes: notes.trim(),
        })
        if (success) {
            onClose()
        }
    }

    const handleClose = () => {
        if (!editingInProgress) onClose()
    }

    return (
        <Sheet
            open
            size="lg"
            title="Modify Singer or Song"
            subtitle="Edit Request Details"
            labelledBy="edit-request-modal-title"
            closeLabel="Close modal"
            onClose={handleClose}
            footer={
                <>
                    <Button
                        type="button"
                        variant="secondary"
                        onClick={handleClose}
                        disabled={editingInProgress}
                    >
                        Cancel
                    </Button>
                    <Button
                        type="submit"
                        form={formId}
                        variant="go"
                        disabled={editingInProgress || !singerName.trim() || !songTitle.trim()}
                    >
                        {editingInProgress ? 'Saving...' : 'Save Changes'}
                    </Button>
                </>
            }
        >
            <form id={formId} class="kj-dialog-stack" onSubmit={handleSave}>
                <div>
                    <label htmlFor={singerId} class="kj-dialog-label kj-dialog-label--micro">
                        Singer Name *
                    </label>
                    <input
                        id={singerId}
                        type="text"
                        class="kj-dialog-input"
                        value={singerName}
                        onInput={e => setSingerName(e.target.value)}
                        placeholder="Enter singer name..."
                        required
                    />
                </div>

                <div>
                    <label htmlFor={titleId} class="kj-dialog-label kj-dialog-label--micro">
                        Song Title *
                    </label>
                    <input
                        id={titleId}
                        type="text"
                        class="kj-dialog-input"
                        value={songTitle}
                        onInput={e => setSongTitle(e.target.value)}
                        placeholder="e.g. Bohemian Rhapsody"
                        required
                    />
                </div>

                <div>
                    <label htmlFor={artistId} class="kj-dialog-label kj-dialog-label--micro">
                        Artist Name
                    </label>
                    <input
                        id={artistId}
                        type="text"
                        class="kj-dialog-input"
                        value={songArtist}
                        onInput={e => setSongArtist(e.target.value)}
                        placeholder="e.g. Queen"
                    />
                </div>

                <div>
                    <div class="kj-dialog-label kj-dialog-label--micro">
                        Key / Pitch Change ({keyChange === 0 ? 'Standard' : (keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`)})
                    </div>
                    <div class="kj-pitch-list">
                        {QUICK_KEY_OFFSETS.map(offset => (
                            <button
                                key={offset}
                                type="button"
                                class={`kj-pitch-btn${keyChange === offset ? ' is-active' : ''}`}
                                aria-pressed={keyChange === offset}
                                onClick={() => setKeyChange(offset)}
                            >
                                {offset === 0 ? '0 (Standard)' : (offset > 0 ? `+${offset}♯` : `${offset}♭`)}
                            </button>
                        ))}
                    </div>
                </div>

                <div>
                    <label htmlFor={notesId} class="kj-dialog-label kj-dialog-label--micro">
                        Singer Notes / Instructions
                    </label>
                    <input
                        id={notesId}
                        type="text"
                        class="kj-dialog-input"
                        value={notes}
                        onInput={e => setNotes(e.target.value)}
                        placeholder="e.g. Duet with friend, Birthday shoutout..."
                    />
                </div>
            </form>
        </Sheet>
    )
}
