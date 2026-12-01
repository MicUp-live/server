import { useState, useEffect } from 'preact/hooks'
import { api } from '../../../api/client.js'
import { filterHostableSongbooks } from '../../../utils/songbookPermissions.js'
import { showToast } from '../../../components/Toast.jsx'
import { Button, Field, Sheet } from '../../../components/ui/index.js'
import './QueueDialogs.css'

export function RestartShowModal({
    isOpen,
    onClose,
    currentEvent,
    songbooks = [],
    onRestartShow,
    restarting = false,
}) {
    const [restartClearQueue, setRestartClearQueue] = useState(true)
    const hostableSongbooks = filterHostableSongbooks(songbooks)
    const isDetached = !!currentEvent && (currentEvent.songbook_id === '' || !!currentEvent.detached_songbook_name)
    const [replacementSongbookId, setReplacementSongbookId] = useState('')
    const [rebinding, setRebinding] = useState(false)

    useEffect(() => {
        if (isOpen && isDetached) {
            setReplacementSongbookId(hostableSongbooks[0]?.id || '')
        }
    }, [isOpen, isDetached, songbooks])

    if (!isOpen || !currentEvent) return null

    const busy = restarting || rebinding
    const close = () => {
        if (!busy) onClose()
    }

    const handleRestart = async () => {
        if (isDetached) {
            if (!replacementSongbookId) return
            setRebinding(true)
            try {
                await api.patch(`/events/${currentEvent.id}`, { songbook_id: replacementSongbookId })
            } catch (err) {
                showToast(err.message || 'Failed to assign replacement songbook', 'error')
                setRebinding(false)
                return
            }
            setRebinding(false)
        }
        if (await onRestartShow(restartClearQueue)) onClose()
    }

    return (
        <Sheet
            title={`Restart "${currentEvent.name}"`}
            labelledBy="restart-show-title"
            onClose={close}
            footer={(
                <>
                    <Button onClick={close} disabled={busy}>Cancel</Button>
                    <Button variant="main" onClick={handleRestart} disabled={busy || (isDetached && !replacementSongbookId)}>
                        {busy ? 'Restarting...' : 'Restart Show Now'}
                    </Button>
                </>
            )}
        >
            <p>Singers can use the same join code (<strong>{currentEvent.join_code}</strong>) when the show restarts.</p>

            {isDetached && (
                <div class="restart-songbook-warning">
                    <p>Original songbook removed{currentEvent.detached_songbook_name ? ` ("${currentEvent.detached_songbook_name}")` : ''}.</p>
                    {hostableSongbooks.length > 0 ? (
                        <Field id="restart-songbook" label="Replacement songbook">
                            <select
                                id="restart-songbook"
                                class="ui-field__control"
                                value={replacementSongbookId}
                                onChange={e => setReplacementSongbookId(e.target.value)}
                            >
                                {hostableSongbooks.map(sb => (
                                    <option key={sb.id} value={sb.id}>{sb.name}</option>
                                ))}
                            </select>
                        </Field>
                    ) : (
                        <p>Create a songbook or get hosting access to another songbook before restarting.</p>
                    )}
                </div>
            )}

            <label class="restart-queue-option">
                <input
                    type="checkbox"
                    checked={restartClearQueue}
                    onChange={e => setRestartClearQueue(e.target.checked)}
                />
                <span>
                    Start with a fresh queue
                    <small>Archives pending requests from the previous session.</small>
                </span>
            </label>
        </Sheet>
    )
}
