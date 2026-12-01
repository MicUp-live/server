import { Icon } from './ui/Icon.jsx'
import './Banner.css'

const BANNER_ICON_NAMES = {
    error: 'alert',
    success: 'check',
    warning: 'alert',
    info: 'info',
}

export function Banner({ type = 'info', message, children }) {
    if (!message && !children) return null
    const iconName = BANNER_ICON_NAMES[type] || BANNER_ICON_NAMES.info

    if (type === 'error') {
        return (
            <div class={`banner banner-${type}`} role="alert">
                <Icon name={iconName} size={16} class="banner-icon" />
                <span class="banner-body">{message || children}</span>
            </div>
        )
    }

    return (
        <output class={`banner banner-${type}`}>
            <Icon name={iconName} size={16} class="banner-icon" />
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
