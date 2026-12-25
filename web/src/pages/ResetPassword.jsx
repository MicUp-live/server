import { useState } from 'preact/hooks'
import { route } from 'preact-router'
import { api } from '../api/client'
import { ErrorBanner } from '../components/Banner'
import { Button, Icon } from '../components/ui/index.js'
import '../components/AccountDialogs.css'

export function ResetPassword() {
    const [tokenFromLink] = useState(() => {
        if (typeof window === 'undefined') return ''
        return new URLSearchParams(window.location.search).get('token') || ''
    })
    const [token, setToken] = useState(tokenFromLink)
    const [password, setPassword] = useState('')
    const [confirmPassword, setConfirmPassword] = useState('')
    const [revokePasskeys, setRevokePasskeys] = useState(false)
    const [revokeApiKeys, setRevokeApiKeys] = useState(false)
    const [submitting, setSubmitting] = useState(false)
    const [error, setError] = useState('')
    const [success, setSuccess] = useState(false)

    const handleSubmit = async (e) => {
        e.preventDefault()
        setError('')

        if (!token.trim()) {
            setError('Missing or invalid password reset token.')
            return
        }
        if (password.length < 8) {
            setError('Password must be at least 8 characters long.')
            return
        }
        if (password !== confirmPassword) {
            setError('Passwords do not match.')
            return
        }

        setSubmitting(true)
        try {
            await api.post('/auth/reset-password', {
                token: token.trim(),
                password: password,
                revoke_passkeys: revokePasskeys,
                revoke_api_keys: revokeApiKeys,
            })
            setSuccess(true)
        } catch (err) {
            setError(err.message || 'Failed to reset password. The link may have expired.')
        } finally {
            setSubmitting(false)
        }
    }

    return (
        <div class="container-narrow auth-page">
            <div class="card auth-card">
                <h2 class="auth-title">
                    <Icon name="key" size={22} />
                    <span>Set New Password</span>
                </h2>
                <p class="auth-subtitle">
                    Choose a secure new password for your MicUp account.
                </p>

                {error && <ErrorBanner message={error} />}

                {success ? (
                    <div class="acct-stack">
                        <div class="auth-badge-circle auth-badge-circle--success">
                            <Icon name="check" size={28} />
                        </div>
                        <h3 class="auth-verify-title auth-verify-title--success">Password Updated!</h3>
                        <p class="auth-verify-copy">
                            Your password has been reset successfully. You can now sign in with your new credentials.
                        </p>
                        <Button variant="primary" size="lg" block onClick={() => route('/login')}>
                            Sign In Now
                        </Button>
                    </div>
                ) : (
                    <form onSubmit={handleSubmit}>
                        {!tokenFromLink && (
                            <div>
                                <label for="reset-token" class="auth-field-label">
                                    Reset Token
                                </label>
                                <input
                                    type="text"
                                    id="reset-token"
                                    class="auth-input"
                                    value={token}
                                    onInput={(e) => setToken(e.target.value)}
                                    placeholder="Paste token from email"
                                    required
                                />
                            </div>
                        )}

                        <label for="new-password" class="auth-field-label">
                            New Password
                        </label>
                        <input
                            type="password"
                            id="new-password"
                            class="auth-input"
                            autocomplete="new-password"
                            maxLength={128}
                            placeholder="At least 8 characters"
                            value={password}
                            onInput={(e) => setPassword(e.target.value)}
                            required
                            autoFocus
                        />

                        <label for="confirm-password" class="auth-field-label">
                            Confirm New Password
                        </label>
                        <input
                            type="password"
                            id="confirm-password"
                            class="auth-input--last"
                            autocomplete="new-password"
                            maxLength={128}
                            placeholder="Re-enter your new password"
                            value={confirmPassword}
                            onInput={(e) => setConfirmPassword(e.target.value)}
                            required
                        />

                        <div class="auth-checkbox-group">
                            <label class="auth-checkbox-label">
                                <input
                                    type="checkbox"
                                    checked={revokePasskeys}
                                    onChange={(e) => setRevokePasskeys(e.currentTarget.checked)}
                                />
                                <span>Also remove all passkeys on this account</span>
                            </label>
                            <label class="auth-checkbox-label">
                                <input
                                    type="checkbox"
                                    checked={revokeApiKeys}
                                    onChange={(e) => setRevokeApiKeys(e.currentTarget.checked)}
                                />
                                <span>Also revoke all developer API keys</span>
                            </label>
                        </div>

                        <Button type="submit" variant="primary" size="lg" block disabled={submitting}>
                            {submitting ? 'Resetting password...' : 'Reset Password'}
                        </Button>

                        <p class="auth-footer-note">
                            <a href="/login">Back to Sign In</a>
                        </p>
                    </form>
                )}
            </div>
        </div>
    )
}
