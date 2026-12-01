import { useEffect, useState } from 'preact/hooks'
import { api } from '../../../api/client.js'
import { ErrorBanner } from '../../../components/Banner.jsx'
import { Spinner } from '../../../components/Spinner.jsx'
import { showToast } from '../../../components/Toast.jsx'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import './QueueDialogs.css'

export function ManageAccessModal({ isOpen, songbook, onClose }) {
    const [loading, setLoading] = useState(true)
    const [members, setMembers] = useState([])
    const [invitations, setInvitations] = useState([])
    const [email, setEmail] = useState('')
    const [canEditCatalog, setCanEditCatalog] = useState(false)
    const [canHostShows, setCanHostShows] = useState(true)
    const [submitting, setSubmitting] = useState(false)
    const [busyId, setBusyId] = useState('')
    const [error, setError] = useState('')
    const [confirmRemove, setConfirmRemove] = useState(null)

    const loadAccess = async () => {
        if (!songbook?.id) return
        setLoading(true)
        setError('')
        try {
            const data = await api.get(`/songbooks/${songbook.id}/access`)
            setMembers(data?.members || [])
            setInvitations(data?.invitations || [])
        } catch (err) {
            setError(err.message || 'Failed to load access settings')
        } finally {
            setLoading(false)
        }
    }

    useEffect(() => {
        if (isOpen && songbook?.id) {
            setConfirmRemove(null)
            // Errors are caught and reflected in modal error state inside loadAccess().
            void loadAccess()
        }
    }, [isOpen, songbook?.id])

    if (!isOpen || !songbook) return null

    const handleInvite = async (e) => {
        e.preventDefault()
        if (!email.trim() || (!canEditCatalog && !canHostShows)) return
        setSubmitting(true)
        setError('')
        try {
            const res = await api.post(`/songbooks/${songbook.id}/invitations`, {
                email: email.trim(),
                can_edit_catalog: canEditCatalog,
                can_host_shows: canHostShows,
            })
            setEmail('')
            if (res?.delivery_failed) {
                showToast('Invitation saved as pending, but email delivery failed. You can retry below.', 'error')
            } else {
                showToast('Invitation sent')
            }
            await loadAccess()
        } catch (err) {
            setError(err.message || 'Failed to send invitation')
        } finally {
            setSubmitting(false)
        }
    }

    const handleResend = async (inv) => {
        setBusyId(inv.id)
        setError('')
        try {
            const res = await api.post(`/songbooks/${songbook.id}/invitations/${inv.id}/resend`, {})
            if (res?.delivery_failed) {
                showToast('New link created, but email delivery failed. Try again shortly.', 'error')
            } else {
                showToast(`Resent invitation to ${inv.recipient_email}`)
            }
            await loadAccess()
        } catch (err) {
            setError(err.message || 'Failed to resend invitation')
        } finally {
            setBusyId('')
        }
    }

    const handleCancelInvite = async (inv) => {
        setBusyId(inv.id)
        setError('')
        try {
            await api.delete(`/songbooks/${songbook.id}/invitations/${inv.id}`)
            showToast('Invitation canceled')
            await loadAccess()
        } catch (err) {
            setError(err.message || 'Failed to cancel invitation')
        } finally {
            setBusyId('')
        }
    }

    const handleToggleMemberPermission = async (member, field) => {
        const nextEdit = field === 'edit' ? !member.can_edit_catalog : member.can_edit_catalog
        const nextHost = field === 'host' ? !member.can_host_shows : member.can_host_shows
        if (!nextEdit && !nextHost) {
            setConfirmRemove(member)
            return
        }
        setBusyId(member.user_id)
        setError('')
        try {
            await api.patch(`/songbooks/${songbook.id}/members/${member.user_id}`, {
                can_edit_catalog: nextEdit,
                can_host_shows: nextHost,
            })
            showToast('Permissions updated')
            await loadAccess()
        } catch (err) {
            setError(err.message || 'Failed to update member permissions')
        } finally {
            setBusyId('')
        }
    }

    const handleConfirmRemove = async () => {
        if (!confirmRemove) return
        setBusyId(confirmRemove.user_id)
        setError('')
        try {
            await api.delete(`/songbooks/${songbook.id}/members/${confirmRemove.user_id}`)
            showToast(`Removed ${confirmRemove.display_name || confirmRemove.email}`)
            setConfirmRemove(null)
            await loadAccess()
        } catch (err) {
            setError(err.message || 'Failed to remove collaborator')
        } finally {
            setBusyId('')
        }
    }

    return (
        <Sheet
            open
            size="lg"
            title={songbook.name}
            subtitle="Manage Access"
            labelledBy="manage-access-title"
            closeLabel="Close manage access modal"
            onClose={onClose}
        >
            <div class="kj-dialog-stack">
                {error && <ErrorBanner message={error} />}

                <form onSubmit={handleInvite} class="kj-dialog-panel kj-dialog-stack kj-dialog-stack--sm">
                    <div class="kj-dialog-panel__title">Invite a collaborator</div>
                    <input
                        type="email"
                        class="kj-dialog-input kj-dialog-input--surface"
                        value={email}
                        onInput={e => setEmail(e.target.value)}
                        placeholder="Recipient email address"
                        aria-label="Recipient email address"
                        required
                    />
                    <label class="kj-dialog-check-row kj-dialog-check-row--compact">
                        <input
                            type="checkbox"
                            checked={canEditCatalog}
                            onChange={e => setCanEditCatalog(e.target.checked)}
                        />
                        <span>
                            <strong class="kj-dialog-check-title">Edit catalog</strong>
                            <span class="kj-dialog-check-desc kj-dialog-check-desc--block">
                                Read managed song data, add/edit/remove tracks, import and sync. Includes catalog-wide actions such as clear and replacement imports.
                            </span>
                        </span>
                    </label>
                    <label class="kj-dialog-check-row kj-dialog-check-row--compact">
                        <input
                            type="checkbox"
                            checked={canHostShows}
                            onChange={e => setCanHostShows(e.target.checked)}
                        />
                        <span>
                            <strong class="kj-dialog-check-title">Host shows</strong>
                            <span class="kj-dialog-check-desc kj-dialog-check-desc--block">
                                Start and run their own shows using this book, even when the book is private.
                            </span>
                        </span>
                    </label>
                    <div>
                        <Button
                            type="submit"
                            variant="primary"
                            size="sm"
                            disabled={submitting || !email.trim() || (!canEditCatalog && !canHostShows)}
                        >
                            {submitting ? 'Sending...' : 'Send invitation'}
                        </Button>
                    </div>
                </form>

                {confirmRemove && (
                    <div role="alert" class="kj-dialog-panel kj-dialog-panel--danger kj-dialog-stack kj-dialog-stack--xs">
                        <strong>Remove {confirmRemove.display_name || confirmRemove.email}?</strong>
                        <p class="kj-dialog-hint kj-dialog-hint--muted">
                            Removing editing access stops new edits immediately (an import already accepted for processing can finish; incomplete uploads cannot submit). Removing hosting access prevents starting new shows, switching an event onto this book, or restarting an ended show with it; any already active or paused show can still finish, including resuming from pause.
                        </p>
                        <div class="kj-footer-actions">
                            <Button type="button" variant="danger" size="sm" onClick={handleConfirmRemove} disabled={busyId === confirmRemove.user_id}>
                                {busyId === confirmRemove.user_id ? 'Removing...' : 'Confirm Remove'}
                            </Button>
                            <Button type="button" variant="secondary" size="sm" onClick={() => setConfirmRemove(null)}>
                                Cancel
                            </Button>
                        </div>
                    </div>
                )}

                {loading ? (
                    <Spinner label="Loading collaborators..." />
                ) : (
                    <>
                        <div>
                            <div class="kj-dialog-label">
                                Accepted members ({members.length})
                            </div>
                            {members.length === 0 ? (
                                <p class="kj-dialog-hint kj-dialog-hint--flush">
                                    Only you currently have access to this songbook.
                                </p>
                            ) : (
                                <div class="kj-dialog-stack kj-dialog-stack--xs">
                                    {members.map(m => (
                                        <div key={m.user_id} class="kj-access-row">
                                            <div>
                                                <div class="kj-weights-row__name">{m.display_name || m.email}</div>
                                                {m.email && <div class="kj-dialog-check-desc">{m.email}</div>}
                                            </div>
                                            <div class="kj-access-perms">
                                                <label class="kj-access-check">
                                                    <input type="checkbox" checked={m.can_edit_catalog} disabled={busyId === m.user_id} onChange={() => handleToggleMemberPermission(m, 'edit')} />
                                                    Edit catalog
                                                </label>
                                                <label class="kj-access-check">
                                                    <input type="checkbox" checked={m.can_host_shows} disabled={busyId === m.user_id} onChange={() => handleToggleMemberPermission(m, 'host')} />
                                                    Host shows
                                                </label>
                                                <Button type="button" variant="secondary" size="sm" onClick={() => setConfirmRemove(m)} disabled={busyId === m.user_id}>
                                                    Remove
                                                </Button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            )}
                        </div>

                        <div>
                            <div class="kj-dialog-label">
                                Pending invitations ({invitations.length})
                            </div>
                            {invitations.length === 0 ? (
                                <p class="kj-dialog-hint kj-dialog-hint--flush">
                                    No pending invitations.
                                </p>
                            ) : (
                                <div class="kj-dialog-stack kj-dialog-stack--xs">
                                    {invitations.map(inv => (
                                        <div key={inv.id} class="kj-access-row">
                                            <div>
                                                <div class="kj-weights-row__name">{inv.recipient_email}</div>
                                                <div class="kj-dialog-check-desc">
                                                    {[inv.can_edit_catalog && 'Edit catalog', inv.can_host_shows && 'Host shows'].filter(Boolean).join(' · ')}
                                                    {inv.expires_at ? ` · Expires ${new Date(inv.expires_at).toLocaleDateString()}` : ''}
                                                </div>
                                                {inv.send_error ? (
                                                    <div class="kj-access-err">
                                                        <Icon name="alert" size={14} />
                                                        <span>Email delivery failed — click Retry to send a fresh link.</span>
                                                    </div>
                                                ) : !inv.last_sent_at ? (
                                                    <div class="kj-access-err">
                                                        <Icon name="alert" size={14} />
                                                        <span>Email delivery was not confirmed — click Retry to send a fresh link.</span>
                                                    </div>
                                                ) : null}
                                            </div>
                                            <div class="kj-footer-actions">
                                                <Button type="button" variant="secondary" size="sm" onClick={() => handleResend(inv)} disabled={busyId === inv.id}>
                                                    {(inv.send_error || !inv.last_sent_at) ? 'Retry' : 'Resend'}
                                                </Button>
                                                <Button type="button" variant="secondary" size="sm" onClick={() => handleCancelInvite(inv)} disabled={busyId === inv.id}>
                                                    Cancel
                                                </Button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            )}
                        </div>
                    </>
                )}
            </div>
        </Sheet>
    )
}
