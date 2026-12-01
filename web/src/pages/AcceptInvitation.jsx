import { useEffect, useState } from 'preact/hooks'
import { route } from 'preact-router'
import { api } from '../api/client.js'
import { user, isLoggedIn, logout, requestEmailVerification } from '../auth/store.js'
import { Spinner } from '../components/Spinner.jsx'
import { ErrorBanner } from '../components/Banner.jsx'
import { showToast } from '../components/Toast.jsx'
import { Badge } from '../components/ui/Badge.jsx'
import { Button } from '../components/ui/Button.jsx'
import { savePendingInvitationReturn, clearPendingInvitationReturn } from '../utils/songbookPermissions.js'
import '../components/Banner.css'

async function loadInvitationPreview(rawToken, isCancelled, { setPreview, setError, setLoading }) {
    setLoading(true)
    setError('')
    try {
        const data = await api.get(`/songbook-invitations/preview?token=${encodeURIComponent(rawToken)}`)
        if (!isCancelled()) setPreview(data)
    } catch (err) {
        if (!isCancelled()) {
            setPreview(null)
            setError(err.message || 'This invitation link is invalid, canceled, or has already been used.')
        }
    } finally {
        if (!isCancelled()) setLoading(false)
    }
}

function InvitationPreviewCard({ preview }) {
    const expiresLabel = preview.expired
        ? 'This invitation has expired.'
        : `Expires ${new Date(preview.expires_at).toLocaleString()}`

    return (
        <div class="invite-preview">
            <div class="invite-preview__name">
                {preview.songbook_name}
            </div>
            <div class="invite-preview__meta">
                Invited by <strong>{preview.inviter_name}</strong> for <strong>{preview.recipient_email}</strong>
            </div>
            <div class="invite-preview__badges">
                {preview.can_edit_catalog && <Badge>Edit catalog</Badge>}
                {preview.can_host_shows && <Badge>Host shows</Badge>}
            </div>
            {preview.expires_at && (
                <div class="invite-preview__exp">
                    {expiresLabel}
                </div>
            )}
        </div>
    )
}

function InvitationActions({
    preview,
    loggedIn,
    currentUserEmail,
    encodedReturn,
    accepting,
    resendingVerify,
    onAccept,
    onResendVerification,
    onSwitchAccount,
}) {
    if (preview.expired || preview.status !== 'pending') {
        const message = preview.expired
            ? 'This invitation has expired. Ask the songbook owner to send a new one.'
            : 'This invitation is no longer active.'
        return <ErrorBanner message={message} />
    }

    if (!loggedIn) {
        return (
            <div class="invite-stack invite-stack--sm">
                <p class="invite-lead">
                    Sign in or create a MicUp host account using <strong>{preview.recipient_email}</strong> to accept this invitation.
                </p>
                <Button variant="main" block href={`/login?returnTo=${encodedReturn}`}>
                    Sign In to Accept
                </Button>
                <Button variant="secondary" block href={`/login?mode=register&isHost=1&returnTo=${encodedReturn}`}>
                    Create Host Account
                </Button>
            </div>
        )
    }

    if (!preview.email_matches) {
        return (
            <div class="invite-stack invite-stack--sm">
                <ErrorBanner message={`You are signed in as ${currentUserEmail}, but this invitation was sent to ${preview.recipient_email}.`} />
                <Button type="button" variant="secondary" block onClick={onSwitchAccount}>
                    Sign Out &amp; Switch Account
                </Button>
            </div>
        )
    }

    if (!preview.is_host) {
        return <ErrorBanner message="Your account is not enabled as a karaoke host. Update your profile to enable host features before accepting." />
    }

    if (!preview.email_verified) {
        return (
            <div class="invite-stack invite-stack--sm">
                <ErrorBanner message="Please verify your email address before accepting this invitation. Once verified, you can return right back here." />
                <Button type="button" variant="main" block onClick={onResendVerification} disabled={resendingVerify}>
                    {resendingVerify ? 'Sending...' : 'Resend Verification Email'}
                </Button>
            </div>
        )
    }

    return (
        <Button type="button" variant="main" block onClick={onAccept} disabled={accepting}>
            {accepting ? 'Accepting...' : 'Accept Invitation'}
        </Button>
    )
}

function InvitationBody({ loading, error, preview, actionProps }) {
    if (loading) return <Spinner label="Checking invitation..." />
    if (error) return <ErrorBanner message={error} />
    if (!preview) return null

    return (
        <div class="invite-stack">
            <InvitationPreviewCard preview={preview} />
            <InvitationActions preview={preview} {...actionProps} />
        </div>
    )
}

export function AcceptInvitation() {
    const [token, setToken] = useState('')
    const [preview, setPreview] = useState(null)
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState('')
    const [accepting, setAccepting] = useState(false)
    const [resendingVerify, setResendingVerify] = useState(false)

    const currentUser = user.value
    const loggedIn = isLoggedIn.value

    useEffect(() => {
        const params = new URLSearchParams(window.location.search)
        const raw = (params.get('token') || '').trim()
        setToken(raw)
        if (!raw) {
            setError('Missing invitation token.')
            setLoading(false)
            return
        }
        savePendingInvitationReturn(`/invitations/accept?token=${encodeURIComponent(raw)}`)

        let cancelled = false
        void loadInvitationPreview(raw, () => cancelled, { setPreview, setError, setLoading })
        return () => { cancelled = true }
    }, [loggedIn, currentUser?.id, currentUser?.email_verified])

    const handleAccept = async () => {
        setAccepting(true)
        setError('')
        try {
            await api.post('/songbook-invitations/accept', { token })
            clearPendingInvitationReturn()
            showToast(`Joined "${preview?.songbook_name || 'songbook'}"!`)
            route('/kj/songbooks', true)
        } catch (err) {
            setError(err.message || 'Unable to accept invitation')
        } finally {
            setAccepting(false)
        }
    }

    const handleResendVerification = async () => {
        setResendingVerify(true)
        try {
            await requestEmailVerification()
            showToast('Verification email sent! Check your inbox and return here after verifying.')
        } catch (err) {
            showToast(err.message || 'Failed to send verification email', 'error')
        } finally {
            setResendingVerify(false)
        }
    }

    const handleSwitchAccount = async () => {
        await logout()
        const returnPath = `/invitations/accept?token=${encodeURIComponent(token)}`
        route(`/login?returnTo=${encodeURIComponent(returnPath)}`, true)
    }

    const returnPath = token ? `/invitations/accept?token=${encodeURIComponent(token)}` : '/kj/songbooks'
    const encodedReturn = encodeURIComponent(returnPath)

    return (
        <div class="container-narrow invite-shell">
            <div class="card invite-card">
                <div class="invite-eyebrow">
                    Songbook Collaboration
                </div>
                <h2 class="invite-title">Songbook Invitation</h2>

                <InvitationBody
                    loading={loading}
                    error={error}
                    preview={preview}
                    actionProps={{
                        loggedIn,
                        currentUserEmail: currentUser?.email,
                        encodedReturn,
                        accepting,
                        resendingVerify,
                        onAccept: handleAccept,
                        onResendVerification: handleResendVerification,
                        onSwitchAccount: handleSwitchAccount,
                    }}
                />
            </div>
        </div>
    )
}
