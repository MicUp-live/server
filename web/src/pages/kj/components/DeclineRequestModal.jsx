import { useState, useEffect } from 'preact/hooks'
import { Button, Field, Sheet } from '../../../components/ui/index.js'
import './QueueDialogs.css'

const QUICK_DECLINE_REASONS = [
    'Missing / corrupted track file',
    'Song already performed tonight',
    'Closing time / Last call reached',
    'Singer not present in venue',
    'Duplicate request in queue',
]

export function DeclineRequestModal({
    targetRequest,
    onClose,
    onConfirmDecline,
    decliningInProgress = false,
}) {
    const [declineReasonText, setDeclineReasonText] = useState(QUICK_DECLINE_REASONS[0])

    useEffect(() => {
        if (targetRequest) setDeclineReasonText(QUICK_DECLINE_REASONS[0])
    }, [targetRequest])

    if (!targetRequest) return null

    const close = () => {
        if (!decliningInProgress) onClose()
    }

    const handleConfirm = async (event) => {
        event.preventDefault()
        if (await onConfirmDecline(targetRequest, declineReasonText)) onClose()
    }

    return (
        <Sheet
            title={`Decline: "${targetRequest.song_title}"`}
            subtitle={`Singer: ${targetRequest.singer_name}`}
            labelledBy="decline-modal-title"
            onClose={close}
            footer={(
                <>
                    <Button onClick={close} disabled={decliningInProgress}>Cancel</Button>
                    <Button type="submit" variant="danger" form="decline-request-form" disabled={decliningInProgress || !declineReasonText.trim()}>
                        {decliningInProgress ? 'Declining...' : 'Confirm Decline'}
                    </Button>
                </>
            )}
        >
            <div role="group" aria-label="Quick reasons" class="decline-reasons">
                {QUICK_DECLINE_REASONS.map(reason => (
                    <Button
                        key={reason}
                        size="sm"
                        aria-pressed={declineReasonText === reason}
                        onClick={() => setDeclineReasonText(reason)}
                    >
                        {reason}
                    </Button>
                ))}
            </div>
            <form id="decline-request-form" onSubmit={handleConfirm}>
                <Field
                    id="decline-reason"
                    label="Reason sent to singer"
                    value={declineReasonText}
                    onInput={e => setDeclineReasonText(e.target.value)}
                    placeholder="Enter reason or select a chip above..."
                    required
                />
            </form>
        </Sheet>
    )
}
