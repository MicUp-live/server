import { toasts, dismissToast } from '../toastState.js'
import { Icon } from './Icon.jsx'

const ICONS = { success: 'check', error: 'alert', warning: 'alert', info: 'info', stage: 'mic' }

/**
 * Single stacking toast region: below the sticky header on desktop, at the
 * bottom above the safe area on phones so it never covers a header.
 * Rendered once by the app shell.
 */
export function ToastRegion() {
    const list = toasts.value
    return (
        <div class="ui-toast-region" role="status" aria-live="polite" data-testid="toast-region">
            {list.map(toast => (
                <div key={toast.id} class={`ui-toast ui-toast--${toast.type}`} data-toast-key={toast.key || undefined}>
                    <Icon name={ICONS[toast.type] || 'info'} size={18} class="ui-toast__icon" />
                    <span class="ui-toast__msg">{toast.message}</span>
                    <button type="button" class="ui-toast__close" aria-label="Dismiss" onClick={() => dismissToast(toast.id)}>
                        <Icon name="x" size={16} />
                    </button>
                </div>
            ))}
        </div>
    )
}
