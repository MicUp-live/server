import { useState, useEffect, useId } from 'preact/hooks'
import { Sheet } from '../../../components/ui/Sheet.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import '../../../components/SingerDialogs.css'

export function JoinShowModal({
    isOpen,
    onClose,
    onJoin,
    joining = false,
    joinError = '',
}) {
    const formId = useId()
    const inputId = useId()
    const [joinCodeInput, setJoinCodeInput] = useState('')

    useEffect(() => {
        if (isOpen) {
            setJoinCodeInput('')
        }
    }, [isOpen])

    if (!isOpen) return null

    const handleSubmit = (e) => {
        e.preventDefault()
        const code = joinCodeInput.trim().toUpperCase()
        if (code) {
            onJoin(code)
        }
    }

    return (
        <Sheet
            open
            size="sm"
            eyebrow={<><Icon name="mic" size={14} /><span>Live Show Code</span></>}
            title="Join Tonight's Show"
            labelledBy="join-show-title"
            closeLabel="Close"
            onClose={onClose}
            footer={
                <>
                    <Button type="button" variant="secondary" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button type="submit" form={formId} variant="main" disabled={joining}>
                        {joining ? 'Joining...' : 'Join show'}
                    </Button>
                </>
            }
        >
            <form id={formId} class="singer-dialog-stack" onSubmit={handleSubmit}>
                <p class="singer-dialog-lead">
                    A live queue requires an active event. Enter the Show Code from your KJ to connect to tonight's queue:
                </p>
                {joinError && (
                    <div role="alert" class="singer-dialog-alert singer-dialog-alert--compact">
                        <Icon name="alert" size={14} />
                        <span>{joinError}</span>
                    </div>
                )}
                <div>
                    <label htmlFor={inputId} class="singer-dialog-label singer-dialog-label--compact">
                        Show Code
                    </label>
                    <input
                        id={inputId}
                        type="text"
                        class="singer-dialog-input singer-dialog-input--code singer-dialog-input--code-lg"
                        placeholder="e.g. OMALLEY"
                        value={joinCodeInput}
                        onInput={e => setJoinCodeInput(e.target.value.toUpperCase())}
                        maxLength={16}
                        required
                        autoFocus
                    />
                </div>
            </form>
        </Sheet>
    )
}
