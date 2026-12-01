import { showToast } from '../../../components/Toast.jsx'
import { Button, Icon } from '../../../components/ui/index.js'
import './QueueDialogs.css'

export function generateRandomKioskPin() {
    if (typeof crypto === 'undefined' || typeof crypto.getRandomValues !== 'function') {
        throw new TypeError('Web Crypto API is required to generate a Kiosk PIN')
    }
    const buf = new Uint32Array(1)
    crypto.getRandomValues(buf)
    return String(buf[0] % 10000).padStart(4, '0')
}

export function KioskPinSection({ value, onChange, hasExistingPin = false }) {
    const trimmed = (value || '').trim()

    const handleCopy = async () => {
        if (!trimmed) return
        try {
            await navigator.clipboard.writeText(trimmed)
            showToast('Copied Kiosk PIN!')
        } catch {
            showToast(`Kiosk PIN: ${trimmed}`)
        }
    }

    return (
        <div class="kj-dialog-panel">
            <label htmlFor="settings-kiosk-pin" class="kj-dialog-panel__title">
                <Icon name="lock" size={15} />
                Venue Tablet Kiosk PIN
            </label>
            <div id="settings-kiosk-pin-help" class="kj-dialog-panel__sub">
                Required to exit Venue Tablet Kiosk mode back to host navigation (4–8 digits). Keep this private from singers.
            </div>

            <div class="kj-weights-add-row">
                <input
                    id="settings-kiosk-pin"
                    name="kiosk_pin"
                    type="text"
                    inputMode="numeric"
                    class="kj-dialog-input kj-dialog-input--pin"
                    minLength={4}
                    maxLength={8}
                    autoCorrect="off"
                    autoCapitalize="none"
                    spellCheck={false}
                    autoComplete="off"
                    enterKeyHint="done"
                    aria-describedby="settings-kiosk-pin-help"
                    placeholder="e.g. 4829"
                    value={value}
                    onInput={e => onChange(e.currentTarget.value)}
                />
                <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => onChange(generateRandomKioskPin())}
                >
                    <Icon name="shuffle" size={14} />
                    Random
                </Button>
                <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    disabled={!trimmed}
                    onClick={handleCopy}
                >
                    <Icon name="copy" size={14} />
                    Copy PIN
                </Button>
            </div>

            {!trimmed && hasExistingPin && (
                <div class="kj-dialog-hint kj-dialog-hint--top">
                    Leaving this blank keeps your current PIN unchanged.
                </div>
            )}
        </div>
    )
}
