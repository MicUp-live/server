import { useEffect, useState } from 'preact/hooks'
import { isLoggedIn, passwordLogin, register, loginWithPasskey, registerPasskey } from '../auth/store'
import { isPasskeySupported } from '../utils/webauthn'
import { setScreenName } from '../utils/screenNameStore'
import { route } from 'preact-router'
import { api } from '../api/client'
import { ErrorBanner } from '../components/Banner'
import { Button, Icon } from '../components/ui/index.js'
import '../components/AccountDialogs.css'

const MODE_COPY = {
    signin: {
        icon: 'user',
        title: 'Sign In',
        subtitle: 'Sign in with a biometric passkey or password',
        footerPrompt: "Don't have an account?",
        footerActionLabel: 'Register',
        nextMode: 'register',
    },
    register: {
        icon: 'userPlus',
        title: 'Create Account',
        subtitle: 'Create an account to host karaoke shows or save songbooks',
        footerPrompt: 'Already have an account?',
        footerActionLabel: 'Sign In',
        nextMode: 'signin',
    },
    forgot: {
        icon: 'key',
        title: 'Reset Password',
        subtitle: 'Enter your email to receive a password reset link',
        footerPrompt: 'Remember your password?',
        footerActionLabel: 'Back to Sign In',
        nextMode: 'signin',
    },
}

function getInitialIsHost() {
    if (typeof window === 'undefined') return false
    return new URLSearchParams(window.location.search).get('isHost') === '1'
}

function getInitialMode() {
    if (typeof window === 'undefined') return 'signin'
    return new URLSearchParams(window.location.search).get('mode') === 'register' ? 'register' : 'signin'
}

function getRedirectTarget(returnTo) {
    const queryTarget = typeof window !== 'undefined'
        ? new URLSearchParams(window.location.search).get('returnTo')
        : null
    const dest = queryTarget || returnTo || '/'
    return (dest.startsWith('/login') || dest === '') ? '/' : dest
}

function isObsDockContext(returnTo) {
    if (typeof window === 'undefined') return false
    if (window.obsstudio) return true
    const search = (window.location.search || '').replace(/^\?/, '')
    if (/(?:^|&)dock=1(?:&|$)/.test(search)) return true
    try {
        return /(?:\?|&)dock=1(?:&|$)/.test(decodeURIComponent(getRedirectTarget(returnTo) || ''))
    } catch {
        return false
    }
}

function validatePasswordAuth({ mode, cleanName, cleanEmail, password }) {
    if (mode === 'register' && !cleanName) return 'Name is required to create an account'
    if (!cleanEmail?.includes('@')) return 'A valid email address is required'
    if (!password) return 'Password is required'
    if (mode === 'register' && password.length < 8) return 'Password must be at least 8 characters'
    return ''
}

async function submitPasskeyLogin({ email, returnTo, setError, setPasskeyLoading }) {
    setError('')
    setPasskeyLoading(true)
    try {
        // If email is provided, pass it to narrow credential; otherwise 1-tap discoverable login!
        await loginWithPasskey(email.trim())
        route(getRedirectTarget(returnTo), true)
    } catch (err) {
        setError(err.message || 'Passkey login failed')
    } finally {
        setPasskeyLoading(false)
    }
}

async function submitPasskeyRegister({ displayName, email, isKjHost, returnTo, setError, setPasskeyLoading }) {
    const cleanName = displayName.trim()
    const cleanEmail = email.trim()
    if (!cleanName) {
        setError('Name is required to sign up with a passkey')
        return
    }
    if (!cleanEmail || !cleanEmail.includes('@')) {
        setError('A valid email address is required to sign up with a passkey')
        return
    }
    setError('')
    setPasskeyLoading(true)
    try {
        await registerPasskey({
            displayName: cleanName,
            email: cleanEmail,
            isHost: isKjHost,
            friendlyName: `${cleanName}'s Device`,
        })
        setScreenName(cleanName)
        route(getRedirectTarget(returnTo), true)
    } catch (err) {
        setError(err.message || 'Passkey registration failed')
    } finally {
        setPasskeyLoading(false)
    }
}

async function submitPasswordAuth({ mode, email, password, displayName, isKjHost, returnTo, setError, setSubmitting }) {
    const cleanEmail = email.trim()
    const cleanName = displayName.trim()
    const validationError = validatePasswordAuth({ mode, cleanName, cleanEmail, password })
    if (validationError) {
        setError(validationError)
        return
    }
    setError('')
    setSubmitting(true)

    try {
        if (mode === 'register') {
            await register(cleanEmail, password, cleanName, isKjHost)
            setScreenName(cleanName)
        } else {
            await passwordLogin(cleanEmail, password)
        }
        route(getRedirectTarget(returnTo), true)
    } catch (err) {
        setError(err.message || 'Authentication failed')
    } finally {
        setSubmitting(false)
    }
}

async function submitForgotPassword({ email, setError, setSubmitting, setForgotSuccess }) {
    const cleanEmail = email.trim()
    if (!cleanEmail || !cleanEmail.includes('@')) {
        setError('A valid email address is required')
        return
    }
    setError('')
    setSubmitting(true)
    try {
        const res = await api.post('/auth/forgot-password', { email: cleanEmail })
        setForgotSuccess(res?.message || 'Password reset link sent! Check your inbox.')
    } catch (err) {
        setError(err.message || 'Failed to send password reset email')
    } finally {
        setSubmitting(false)
    }
}

function PasskeySection({ supported, buttonId, compact, onClick, disabled, loading, loadingLabel, idleLabel, caption, dividerLabel }) {
    if (!supported) return null
    return (
        <div class={compact ? 'auth-passkey-box--compact' : 'auth-passkey-box'}>
            <Button
                id={buttonId}
                variant="main"
                size="lg"
                block
                icon="key"
                onClick={onClick}
                disabled={disabled}
            >
                {loading ? loadingLabel : idleLabel}
            </Button>
            <p class="auth-passkey-caption">{caption}</p>

            <div class="auth-divider">
                <div class="auth-divider__line" />
                <span class="auth-divider__text">{dividerLabel}</span>
                <div class="auth-divider__line" />
            </div>
        </div>
    )
}

function SignInView({
    supported,
    email,
    password,
    passkeyLoading,
    submitting,
    onEmailInput,
    onPasswordInput,
    onPasskeyLogin,
    onForgotClick,
    onSubmit,
}) {
    const busy = passkeyLoading || submitting
    return (
        <>
            <PasskeySection
                supported={supported}
                buttonId="btn-passkey-login"
                onClick={onPasskeyLogin}
                disabled={busy}
                loading={passkeyLoading}
                loadingLabel="Prompting Biometrics..."
                idleLabel="Sign In with Passkey"
                caption="Touch ID • Face ID • Windows Hello • Security Key"
                dividerLabel="or use password"
            />

            <form onSubmit={onSubmit} noValidate>
                <label htmlFor="email" class="auth-field-label">Email</label>
                <input
                    type="email"
                    id="email"
                    class="auth-input"
                    autocomplete="email"
                    maxLength={320}
                    placeholder="you@example.com"
                    value={email}
                    onInput={(e) => onEmailInput(e.target.value)}
                />

                <div class="auth-field-header">
                    <label htmlFor="password" class="auth-field-label">Password</label>
                    <button
                        type="button"
                        onClick={onForgotClick}
                        class="auth-link-btn auth-link-btn--sm"
                    >
                        Forgot password?
                    </button>
                </div>
                <input
                    type="password"
                    id="password"
                    class="auth-input--last"
                    autocomplete="current-password"
                    maxLength={128}
                    placeholder="Your password"
                    value={password}
                    onInput={(e) => onPasswordInput(e.target.value)}
                />

                <Button
                    type="submit"
                    variant={supported ? 'secondary' : 'main'}
                    size="lg"
                    block
                    disabled={busy}
                >
                    {submitting ? 'Signing in...' : 'Sign In with Password'}
                </Button>
            </form>
        </>
    )
}

function RegisterView({
    supported,
    displayName,
    email,
    password,
    isKjHost,
    passkeyLoading,
    submitting,
    onDisplayNameInput,
    onEmailInput,
    onPasswordInput,
    onIsKjHostChange,
    onPasskeyRegister,
    onSubmit,
}) {
    const busy = passkeyLoading || submitting
    return (
        <form onSubmit={onSubmit} noValidate>
            <label htmlFor="display-name" class="auth-field-label">
                Screen Name / Stage Name <span class="acct-required">*</span>
            </label>
            <input
                type="text"
                id="display-name"
                class="auth-input"
                autocomplete="name"
                maxLength={50}
                placeholder="Your screen name (e.g. KJ Dave or Rockin Singer)"
                value={displayName}
                onInput={(e) => onDisplayNameInput(e.target.value)}
                required
            />

            <label htmlFor="email" class="auth-field-label">
                Email Address <span class="acct-required">*</span>
            </label>
            <input
                type="email"
                id="email"
                class="auth-input"
                autocomplete="email"
                maxLength={320}
                placeholder="you@example.com"
                value={email}
                onInput={(e) => onEmailInput(e.target.value)}
                required
            />

            <label class="auth-checkbox-row">
                <input
                    type="checkbox"
                    checked={isKjHost}
                    onChange={(e) => onIsKjHostChange(e.target.checked)}
                />
                <span>I am a Karaoke Host (KJ) creating shows</span>
            </label>

            <PasskeySection
                supported={supported}
                buttonId="btn-passkey-register"
                compact
                onClick={onPasskeyRegister}
                disabled={busy}
                loading={passkeyLoading}
                loadingLabel="Creating Passkey..."
                idleLabel="Sign Up with Passkey"
                caption="No password required • Instant biometrics with Touch ID / Face ID"
                dividerLabel="or create with password"
            />

            <label htmlFor="password" class="auth-field-label">Password</label>
            <input
                type="password"
                id="password"
                class="auth-input--last"
                autocomplete="new-password"
                maxLength={128}
                placeholder="At least 8 characters"
                value={password}
                onInput={(e) => onPasswordInput(e.target.value)}
            />

            <Button
                type="submit"
                variant={supported ? 'secondary' : 'main'}
                size="lg"
                block
                disabled={busy}
            >
                {submitting ? 'Creating account...' : 'Create Account with Password'}
            </Button>
        </form>
    )
}

function ForgotPasswordView({ email, submitting, onEmailInput, onSubmit }) {
    return (
        <form onSubmit={onSubmit} noValidate>
            <label htmlFor="email" class="auth-field-label">
                Account Email Address <span class="acct-required">*</span>
            </label>
            <input
                type="email"
                id="email"
                class="auth-input--last"
                autocomplete="email"
                maxLength={320}
                placeholder="you@example.com"
                value={email}
                onInput={(e) => onEmailInput(e.target.value)}
                required
            />

            <Button type="submit" variant="primary" size="lg" block disabled={submitting}>
                {submitting ? 'Sending link...' : 'Send Password Reset Link'}
            </Button>
        </form>
    )
}

export function Login({ returnTo }) {
    const [email, setEmail] = useState('')
    const [password, setPassword] = useState('')
    const [displayName, setDisplayName] = useState('')
    const [isKjHost, setIsKjHost] = useState(getInitialIsHost)
    const [error, setError] = useState('')
    const [submitting, setSubmitting] = useState(false)
    const [passkeyLoading, setPasskeyLoading] = useState(false)
    const [mode, setMode] = useState(getInitialMode)  // 'signin' | 'register' | 'forgot'
    const [forgotSuccess, setForgotSuccess] = useState('')
    const inObsDock = isObsDockContext(returnTo)
    const supported = !inObsDock && isPasskeySupported()

    useEffect(() => {
        if (isLoggedIn.value) route(getRedirectTarget(returnTo), true)
    }, [returnTo, isLoggedIn.value])

    if (isLoggedIn.value) return null

    const switchMode = (nextMode) => {
        setMode(nextMode)
        setError('')
        setForgotSuccess('')
    }

    const handlePasskeyLogin = () => submitPasskeyLogin({ email, returnTo, setError, setPasskeyLoading })
    const handlePasskeyRegister = () => submitPasskeyRegister({
        displayName, email, isKjHost, returnTo, setError, setPasskeyLoading,
    })
    const handlePasswordAuth = (e) => {
        e.preventDefault()
        void submitPasswordAuth({
            mode, email, password, displayName, isKjHost, returnTo, setError, setSubmitting,
        })
    }
    const handleForgotPassword = (e) => {
        e.preventDefault()
        void submitForgotPassword({ email, setError, setSubmitting, setForgotSuccess })
    }

    const copy = MODE_COPY[mode] || MODE_COPY.signin
    let modeView
    if (mode === 'signin') {
        modeView = (
            <SignInView
                supported={supported}
                email={email}
                password={password}
                passkeyLoading={passkeyLoading}
                submitting={submitting}
                onEmailInput={setEmail}
                onPasswordInput={setPassword}
                onPasskeyLogin={handlePasskeyLogin}
                onForgotClick={() => switchMode('forgot')}
                onSubmit={handlePasswordAuth}
            />
        )
    } else if (mode === 'register') {
        modeView = (
            <RegisterView
                supported={supported}
                displayName={displayName}
                email={email}
                password={password}
                isKjHost={isKjHost}
                passkeyLoading={passkeyLoading}
                submitting={submitting}
                onDisplayNameInput={setDisplayName}
                onEmailInput={setEmail}
                onPasswordInput={setPassword}
                onIsKjHostChange={setIsKjHost}
                onPasskeyRegister={handlePasskeyRegister}
                onSubmit={handlePasswordAuth}
            />
        )
    } else {
        modeView = (
            <ForgotPasswordView
                email={email}
                submitting={submitting}
                onEmailInput={setEmail}
                onSubmit={handleForgotPassword}
            />
        )
    }

    return (
        <div class="container-narrow auth-page">
            <div class="card auth-card">
                <h2 class="auth-title">
                    <Icon name={copy.icon} size={22} />
                    <span>{copy.title}</span>
                </h2>
                <p class="auth-subtitle">{copy.subtitle}</p>

                {inObsDock && mode === 'signin' && (
                    <div class="acct-alert acct-alert--warning" role="status">
                        <Icon name="info" size={16} />
                        <span>
                            Running in OBS Browser Dock: sign in with email and password (OBS&apos;s built-in browser does not support passkeys). If your account uses passkeys only, set a password in Account Settings from your regular browser first.
                        </span>
                    </div>
                )}

                {error && <ErrorBanner message={error} />}
                {forgotSuccess && (
                    <div class="acct-alert acct-alert--success">
                        {forgotSuccess}
                    </div>
                )}

                {modeView}

                <p class="auth-footer-note">
                    {copy.footerPrompt}{' '}
                    <button type="button" onClick={() => switchMode(copy.nextMode)} class="auth-link-btn">
                        {copy.footerActionLabel}
                    </button>
                </p>
            </div>
        </div>
    )
}
