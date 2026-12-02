import { useState } from 'preact/hooks'
import { isLoggedIn, isHost, toggleHostMode } from '../auth/store'
import { route } from 'preact-router'
import { Spinner } from './Spinner'
import { showToast } from './Toast'
import { Button } from './ui/Button.jsx'
import { Icon } from './ui/Icon.jsx'
import './Banner.css'

/**
 * KjAuthGate — wraps KJ pages with an auth + host check.
 *
 * If the user is not logged in, redirects to /login with a returnTo parameter.
 * If logged in but not a host, shows a message with a link to enable host mode.
 * Once authenticated and host-enabled, renders children.
 */
export function KjAuthGate({ children }) {
    const [enabling, setEnabling] = useState(false)

    if (!isLoggedIn.value) {
        const returnTo = encodeURIComponent(`${window.location.pathname || ''}${window.location.search || ''}`)
        setTimeout(() => route(`/login?returnTo=${returnTo}`, true), 0)

        return <Spinner label="Redirecting to sign in..." />
    }

    if (!isHost.value) {
        return (
            <div class="container-narrow kj-gate-shell">
                <div class="card kj-gate-card">
                    <div class="kj-gate-icon" aria-hidden="true">
                        <Icon name="mic" size={36} />
                    </div>
                    <h2 class="kj-gate-title">
                        Host Mode Not Enabled
                    </h2>
                    <p class="kj-gate-desc">
                        Your account is currently in Singer mode. Switch to Host mode to create songbooks, launch events, and run the live queue.
                    </p>
                    <div class="page-empty-shell__actions">
                        <Button
                            type="button"
                            variant="main"
                            size="sm"
                            disabled={enabling}
                            onClick={async () => {
                                setEnabling(true)
                                try {
                                    await toggleHostMode()
                                    showToast('Switched to KJ Host mode!')
                                } catch (err) {
                                    showToast(err.message || 'Failed to switch to host mode', 'error')
                                } finally {
                                    setEnabling(false)
                                }
                            }}
                        >
                            {enabling ? 'Enabling Host Mode...' : 'Switch to Host Mode Now'}
                        </Button>
                        <Button href="/" variant="secondary" size="sm">
                            Return Home
                        </Button>
                    </div>
                </div>
            </div>
        )
    }

    return children
}
