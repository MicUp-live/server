import { useId } from 'preact/hooks'
import { showToast } from '../../../components/Toast.jsx'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import './QueueDialogs.css'

export function EditSongModal({ editingSong, onChange, onClose, onSave }) {
    const formId = useId()
    if (!editingSong) return null

    const copyLocation = async () => {
        if (!editingSong.location) return
        try {
            if (navigator.clipboard?.writeText) {
                await navigator.clipboard.writeText(editingSong.location)
                showToast('File path copied')
                return
            }
            const ta = document.createElement('textarea')
            ta.value = editingSong.location
            ta.style.position = 'fixed'
            ta.style.opacity = '0'
            document.body.appendChild(ta)
            ta.select()
            const ok = document.execCommand('copy')
            document.body.removeChild(ta)
            if (ok) showToast('File path copied')
            else showToast('Failed to copy file path', 'error')
        } catch {
            showToast('Failed to copy file path', 'error')
        }
    }

    return (
        <Sheet
            open
            title="Edit Song"
            labelledBy="edit-song-modal-title"
            closeLabel="Close edit song dialog"
            onClose={onClose}
            footer={
                <>
                    <Button type="button" variant="secondary" size="sm" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button type="submit" form={formId} variant="go" size="sm">
                        Save Changes
                    </Button>
                </>
            }
        >
            <form id={formId} class="kj-dialog-stack kj-dialog-stack--sm" onSubmit={onSave}>
                <div class="kj-song-path-box">
                    <div class="kj-dialog-label-row">
                        <span class="kj-sb-edit-label">Original File / Path</span>
                        {editingSong.location && (
                            <Button type="button" variant="secondary" size="sm" onClick={copyLocation}>
                                <Icon name="copy" size={14} />
                                Copy
                            </Button>
                        )}
                    </div>
                    <div class={`kj-song-path-value${editingSong.location ? '' : ' is-empty'}`}>
                        {editingSong.locationLoading
                            ? 'Loading file path...'
                            : editingSong.locationError
                                ? 'Unable to load file path'
                                : (editingSong.location || 'Not recorded (re-import to capture file path)')}
                    </div>
                </div>
                <div class="kj-sb-edit-field">
                    <label htmlFor="edit-song-artist" class="kj-sb-edit-label">
                        Artist *
                    </label>
                    <input
                        id="edit-song-artist"
                        class="kj-dialog-input"
                        value={editingSong.artist}
                        onInput={e => onChange({ ...editingSong, artist: e.target.value })}
                        required
                        autoFocus
                    />
                </div>
                <div class="kj-sb-edit-field">
                    <label htmlFor="edit-song-title" class="kj-sb-edit-label">
                        Title *
                    </label>
                    <input
                        id="edit-song-title"
                        class="kj-dialog-input"
                        value={editingSong.title}
                        onInput={e => onChange({ ...editingSong, title: e.target.value })}
                        required
                    />
                </div>
                <div class="kj-modal-two-col">
                    <div class="kj-sb-edit-field">
                        <label htmlFor="edit-song-disc" class="kj-sb-edit-label">
                            Disc / Code
                        </label>
                        <input
                            id="edit-song-disc"
                            class="kj-dialog-input"
                            value={editingSong.disc}
                            onInput={e => onChange({ ...editingSong, disc: e.target.value })}
                            placeholder="e.g. SC8100-01"
                        />
                    </div>
                    <div class="kj-sb-edit-field">
                        <label htmlFor="edit-song-genre" class="kj-sb-edit-label">
                            Genre
                        </label>
                        <input
                            id="edit-song-genre"
                            class="kj-dialog-input"
                            value={editingSong.genre}
                            onInput={e => onChange({ ...editingSong, genre: e.target.value })}
                            placeholder="e.g. Classic Rock"
                        />
                    </div>
                </div>
                <div class="kj-modal-two-col">
                    <div class="kj-sb-edit-field">
                        <label htmlFor="edit-song-source" class="kj-sb-edit-label">
                            Publisher / Source
                        </label>
                        <input
                            id="edit-song-source"
                            class="kj-dialog-input"
                            value={editingSong.source}
                            onInput={e => onChange({ ...editingSong, source: e.target.value })}
                            placeholder="e.g. Sound Choice"
                        />
                    </div>
                    <div class="kj-sb-edit-field">
                        <label htmlFor="edit-song-video-url" class="kj-sb-edit-label">
                            Video URL
                        </label>
                        <input
                            id="edit-song-video-url"
                            class="kj-dialog-input"
                            value={editingSong.video_url}
                            onInput={e => onChange({ ...editingSong, video_url: e.target.value })}
                            placeholder="https://..."
                        />
                    </div>
                </div>
                <label class="kj-sm-select-all">
                    <input
                        type="checkbox"
                        checked={editingSong.is_available !== false}
                        onChange={e => onChange({ ...editingSong, is_available: e.currentTarget.checked })}
                    />
                    <span>Visible to singers in public songbook</span>
                </label>
            </form>
        </Sheet>
    )
}
