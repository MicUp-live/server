import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../../../components/SingerDialogs.css'

export function KioskExitModal({
    isOpen,
    pinInput,
    onPinInputChange,
    pinError,
    verifyingPin,
    onVerifyPin,
    onClose,
}) {
    if (!isOpen) return null

    return (
        <Sheet
            open
            size="sm"
            title="Exit Kiosk Mode"
            labelledBy="kiosk-exit-title"
            closeLabel="Close"
            onClose={onClose}
            footer={
                <>
                    <Button type="button" variant="secondary" disabled={verifyingPin} onClick={onClose}>
                        Cancel
                    </Button>
                    <Button
                        type="button"
                        variant="main"
                        disabled={verifyingPin || !pinInput.trim()}
                        onClick={onVerifyPin}
                    >
                        {verifyingPin ? 'Verifying...' : 'Unlock'}
                    </Button>
                </>
            }
        >
            <div class="singer-dialog-stack singer-dialog-stack--sm">
                <div class="singer-kiosk-exit-icon" aria-hidden="true">
                    <Icon name="lock" size={28} />
                </div>
                <label htmlFor="kiosk-exit-pin" class="singer-kiosk-exit-label">
                    Enter Host Kiosk PIN to return to navigation:
                </label>

                <input
                    id="kiosk-exit-pin"
                    name="pin"
                    type="password"
                    inputMode="numeric"
                    class="singer-dialog-input singer-dialog-input--pin"
                    autoComplete="off"
                    enterKeyHint="done"
                    placeholder="Enter PIN"
                    value={pinInput}
                    maxLength={8}
                    disabled={verifyingPin}
                    onInput={(e) => onPinInputChange(e.currentTarget.value)}
                    onKeyDown={(e) => { if (e.key === 'Enter' && !e.isComposing && !verifyingPin && pinInput.trim()) onVerifyPin() }}
                    autoFocus
                />

                {pinError && (
                    <p role="alert" class="singer-kiosk-exit-err">
                        <Icon name="alert" size={14} />
                        <span>{pinError}</span>
                    </p>
                )}
            </div>
        </Sheet>
    )
}
