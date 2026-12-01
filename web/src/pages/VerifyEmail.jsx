import { useState, useEffect } from 'preact/hooks'
import { user, isLoggedIn, confirmEmailVerification, requestEmailVerification } from '../auth/store'
import { Spinner } from '../components/Spinner'
import { showToast } from '../components/Toast'
import { Button, Icon } from '../components/ui/index.js'
import { peekPendingInvitationReturn } from '../utils/songbookPermissions.js'
import '../components/AccountDialogs.css'

export function VerifyEmail() {
    const [status, setStatus] = useState('verifying') // 'verifying', 'success', 'error', 'prompt'
    const [errorMessage, setErrorMessage] = useState('')
    const [resending, setResending] = useState(false)

    useEffect(() => {
        const searchParams = new URLSearchParams(window.location.search)
        const token = searchParams.get('token')

        if (!token) {
            setStatus('prompt')
            return
        }

        async function verify() {
            try {
                await confirmEmailVerification(token)
                setStatus('success')
                showToast('Email verified successfully!')
            } catch (err) {
                setStatus('error')
                setErrorMessage(err.message || 'The verification link is invalid or has expired.')
            }
        }

        // Errors are caught and reflected in component state inside verify().
        void verify()
    }, [])

    const handleResend = async () => {
        setResending(true)
        try {
            await requestEmailVerification()
            showToast('New verification email sent! Please check your inbox.')
        } catch (err) {
            showToast(err.message || 'Failed to send verification email.', 'error')
        } finally {
            setResending(false)
        }
    }

    const currentUser = user.value
    const pendingInviteReturn = peekPendingInvitationReturn()

    return (
        <div class="auth-page--centered">
            <div class="auth-card--verify">
                {status === 'verifying' && (
                    <div>
                        <div class="auth-badge-circle">
                            <Spinner size="28px" />
                        </div>
                        <h2 class="auth-verify-title">Verifying Email Address</h2>
                        <p class="auth-verify-copy">
                            Confirming your cryptographic token with MicUp...
                        </p>
                    </div>
                )}

                {status === 'success' && (
                    <div>
                        <div class="auth-badge-circle auth-badge-circle--success">
                            <Icon name="check" size={28} />
                        </div>
                        <h2 class="auth-verify-title auth-verify-title--success">Email Verified!</h2>
                        <p class="auth-verify-copy">
                            Your email address has been successfully verified. You have full access to your MicUp account and notifications.
                        </p>
                        <Button
                            href={pendingInviteReturn || (currentUser?.is_host ? '/kj/songbooks' : '/')}
                            variant="primary"
                            block
                        >
                            {pendingInviteReturn
                                ? 'Return to Songbook Invitation'
                                : (currentUser?.is_host ? 'Go to KJ Dashboard' : 'Explore Karaoke Shows')}
                        </Button>
                    </div>
                )}

                {status === 'error' && (
                    <div>
                        <div class="auth-badge-circle auth-badge-circle--error">
                            <Icon name="alert" size={28} />
                        </div>
                        <h2 class="auth-verify-title auth-verify-title--error">Verification Link Expired</h2>
                        <p class="auth-verify-copy">
                            {errorMessage || 'This verification link is invalid, altered, or has expired after 24 hours.'}
                        </p>

                        <div class="acct-stack acct-stack--sm">
                            {isLoggedIn.value && (
                                <Button
                                    id="btn-resend-verification"
                                    variant="primary"
                                    block
                                    onClick={handleResend}
                                    disabled={resending}
                                >
                                    {resending && <Spinner size="14px" />}
                                    <span>{resending ? 'Sending...' : 'Resend Verification Email'}</span>
                                </Button>
                            )}
                            <Button href="/" variant="secondary" block>
                                Back to MicUp
                            </Button>
                        </div>
                    </div>
                )}

                {status === 'prompt' && (
                    <div>
                        <div class="auth-badge-circle auth-badge-circle--info">
                            <Icon name="mail" size={28} />
                        </div>
                        <h2 class="auth-verify-title">Email Verification</h2>
                        {isLoggedIn.value ? (
                            currentUser?.email_verified ? (
                                <div>
                                    <p class="auth-verify-copy">
                                        Your email address (<strong>{currentUser.email}</strong>) is already verified!
                                    </p>
                                    <Button href="/" variant="primary" block>
                                        Return Home
                                    </Button>
                                </div>
                            ) : (
                                <div>
                                    <p class="auth-verify-copy">
                                        Your email address (<strong>{currentUser.email}</strong>) is currently unverified. Click below to receive a secure verification link.
                                    </p>
                                    <Button
                                        id="btn-send-verification"
                                        variant="primary"
                                        block
                                        onClick={handleResend}
                                        disabled={resending}
                                    >
                                        {resending && <Spinner size="14px" />}
                                        <span>{resending ? 'Sending...' : 'Send Verification Email'}</span>
                                    </Button>
                                </div>
                            )
                        ) : (
                            <div>
                                <p class="auth-verify-copy">
                                    Please sign in to verify or manage your account email address.
                                </p>
                                <Button href="/login" variant="primary" block>
                                    Sign In
                                </Button>
                            </div>
                        )}
                    </div>
                )}
            </div>
        </div>
    )
}
