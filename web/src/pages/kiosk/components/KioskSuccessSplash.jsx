import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../Kiosk.css'

export function KioskSuccessSplash({ successSinger, countdown, onReset }) {
    return (
        <div class="kiosk-state-screen">
            <div class="kiosk-splash-icon" aria-hidden="true">
                <Icon name="check" size={36} />
            </div>
            <h1 class="kiosk-splash-title">
                You're In Line, {successSinger}!
            </h1>
            <p class="kiosk-splash-desc">
                Your song request has been sent to the host. Listen for your name!
            </p>

            <div class="kiosk-splash-timer">
                <span class="kiosk-splash-pill">
                    Screen resets in <strong>{countdown}s</strong>
                </span>
            </div>

            <Button
                type="button"
                variant="main"
                size="lg"
                onClick={onReset}
            >
                All Done! Next Singer →
            </Button>
        </div>
    )
}
