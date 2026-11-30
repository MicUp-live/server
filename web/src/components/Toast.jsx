import { showToast, dismissToast, TOAST_KEYS } from './toastState.js'
import { ToastRegion } from './ui/ToastRegion.jsx'
import './ui/ui.css'

export { showToast, dismissToast, TOAST_KEYS }

/** App-shell toast outlet; delegates to the shared ToastRegion. */
export function Toast() {
    return <ToastRegion />
}
