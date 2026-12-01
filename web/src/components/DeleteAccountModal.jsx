import { useState, useEffect } from 'preact/hooks'
import { deleteAccount } from '../auth/store'
import { showToast } from './Toast'
import { Spinner } from './Spinner'
import { ErrorBanner } from './Banner'
import { Button, Sheet } from './ui/index.js'
import './AccountDialogs.css'

export function DeleteAccountModal({ isOpen, onClose }) {
    const [confirmText, setConfirmText] = useState('')
    const [deleting, setDeleting] = useState(false)
    const [error, setError] = useState('')

    useEffect(() => {
        if (!isOpen) {
            setConfirmText('')
            setError('')
            setDeleting(false)
        }
    }, [isOpen])

    const isMatch = confirmText.trim() === 'DELETE'

    const handleDelete = async (e) => {
        e.preventDefault()
        if (!isMatch) {
            setError("Please type 'DELETE' to confirm account deletion.")
            return
        }

        setError('')
        setDeleting(true)
        try {
            await deleteAccount('DELETE')
            showToast('Your account and personal data have been permanently deleted.')
            onClose()
            window.location.href = '/'
        } catch (err) {
            setError(err.message || 'Failed to delete account. Please try again.')
            setDeleting(false)
        }
    }

    return (
        <Sheet
            open={isOpen}
            onClose={onClose}
            size="sm"
            tone="danger"
            labelledBy="delete-account-modal-title"
            title="Delete Account"
            subtitle="Permanent and irreversible action"
            footer={
                <>
                    <Button variant="secondary" onClick={onClose} disabled={deleting}>
                        Cancel
                    </Button>
                    <Button
                        id="btn-confirm-delete-account"
                        type="submit"
                        form="delete-account-form"
                        variant="danger"
                        disabled={!isMatch || deleting}
                    >
                        {deleting && <Spinner size="14px" />}
                        <span>{deleting ? 'Deleting...' : 'Delete My Account'}</span>
                    </Button>
                </>
            }
        >
            <form id="delete-account-form" onSubmit={handleDelete} class="acct-stack">
                {error && <ErrorBanner message={error} />}

                <p class="acct-lead">
                    Deleting your account will <strong>permanently erase</strong> all your personal data, including your login sessions, registered passkeys, songbooks, song catalogs, and event history.
                </p>

                <div class="acct-confirm-note">
                    To confirm this action, please type <strong>DELETE</strong> in all capitals below:
                </div>

                <label htmlFor="confirm-delete-input" class="sr-only">
                    Type DELETE to confirm
                </label>
                <input
                    id="confirm-delete-input"
                    type="text"
                    class={`acct-delete-input ${isMatch ? 'is-match' : ''}`.trim()}
                    value={confirmText}
                    onInput={(e) => setConfirmText(e.target.value)}
                    placeholder="Type DELETE to confirm"
                    autoFocus
                />
            </form>
        </Sheet>
    )
}
