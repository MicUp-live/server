/**
 * Banner — reusable error/success/warning/info message component.
 *
 * Usage:
 *   <ErrorBanner message={error} />
 *   <SuccessBanner message={success} />
 *   <Banner type="warning" message="Something happened" />
 */

import './Banner.css'

const BANNER_ICONS = {
    error: '⚠',
    success: '✓',
    warning: '⚠',
    info: 'ⓘ',
}

export function Banner({ type = 'info', message, children }) {
    if (!message && !children) return null
    const icon = BANNER_ICONS[type] || BANNER_ICONS.info

    if (type === 'error') {
        return (
            <div class={`banner banner-${type}`} role="alert">
                <span class="banner-icon" aria-hidden="true">{icon}</span>
                <span class="banner-body">{message || children}</span>
            </div>
        )
    }

    return (
        <output class={`banner banner-${type}`}>
            <span class="banner-icon" aria-hidden="true">{icon}</span>
            <span class="banner-body">{message || children}</span>
        </output>
    )
}

export function ErrorBanner({ message, children }) {
    return <Banner type="error" message={message}>{children}</Banner>
}

export function SuccessBanner({ message, children }) {
    return <Banner type="success" message={message}>{children}</Banner>
}
