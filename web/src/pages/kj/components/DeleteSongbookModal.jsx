import { useCallback } from 'preact/hooks'
import { Button, Sheet } from '../../../components/ui/index.js'

export function DeleteSongbookModal({ pendingDelete, deleting, onConfirm, onCancel }) {
    const close = useCallback(() => {
        if (!deleting) onCancel()
    }, [deleting, onCancel])

    if (!pendingDelete) return null
    const { songbook, affectedShowsCount, activeShowsCount } = pendingDelete

    return (
        <Sheet
            title={`Delete "${songbook.name}"?`}
            labelledBy="delete-songbook-title"
            onClose={close}
            footer={(
                <>
                    <Button onClick={close} disabled={deleting}>Cancel</Button>
                    <Button variant="danger" class="ui-btn--wrap" onClick={onConfirm} disabled={deleting}>
                        {deleting ? 'Deleting...' : 'End Linked Shows & Delete Songbook'}
                    </Button>
                </>
            )}
        >
            <p>
                This songbook is linked to <strong>{affectedShowsCount}</strong> collaborator {affectedShowsCount === 1 ? 'show' : 'shows'}
                {activeShowsCount > 0 ? ` (${activeShowsCount} currently live)` : ''}.
            </p>
            <p>
                Confirming deletion will end and detach those shows, keep each host's event and queue history under their existing retention policy, revoke collaborator access, and permanently delete this songbook.
            </p>
        </Sheet>
    )
}
