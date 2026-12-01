import { useState, useEffect, useRef } from 'preact/hooks'
import { user, isLoggedIn, updateProfile } from '../auth/store'
import { getScreenName, setScreenName } from '../utils/screenNameStore'
import { showToast } from './Toast'
import { Spinner } from './Spinner'
import { Button, Field, Icon, Sheet } from './ui/index.js'
import './AccountDialogs.css'

export function EditScreenNameModal({ isOpen, onClose, onUpdated }) {
    const currentUser = user.value
    const currentName = getScreenName(currentUser) || ''
    const [nameInput, setNameInput] = useState(currentName)
    const [saving, setSaving] = useState(false)
    const [error, setError] = useState('')
    const inputRef = useRef(null)

    useEffect(() => {
        if (!isOpen) return
        setNameInput(currentName)
        setError('')
        inputRef.current?.focus()
    }, [isOpen, currentName])

    const handleSave = async (e) => {
        e.preventDefault()
        const trimmed = nameInput.trim()
        if (!trimmed) {
            setError('Screen name cannot be empty.')
            return
        }

        setError('')
        setSaving(true)
        try {
            setScreenName(trimmed)

            if (isLoggedIn.value && user.value) {
                try {
                    await updateProfile({ displayName: trimmed })
                } catch (err) {
                    console.warn('Failed to update remote profile:', err)
                }
            }

            showToast(`Screen name set to "${trimmed}"!`)
            if (onUpdated) onUpdated(trimmed)
            onClose()
        } catch (err) {
            setError(err.message || 'Failed to update screen name.')
        } finally {
            setSaving(false)
        }
    }

    return (
        <Sheet
            open={isOpen}
            onClose={onClose}
            size="sm"
            labelledBy="screen-name-modal-title"
            title="Change Screen Name"
            subtitle="Name shown on the stage screen & host queue"
            footer={
                <>
                    <Button variant="secondary" size="sm" onClick={onClose} disabled={saving}>
                        Cancel
                    </Button>
                    <Button
                        id="btn-save-screen-name"
                        type="submit"
                        form="edit-screen-name-form"
                        variant="primary"
                        size="sm"
                        disabled={saving}
                    >
                        {saving ? <Spinner size="12px" /> : null}
                        <span>{saving ? 'Saving...' : 'Save Name'}</span>
                    </Button>
                </>
            }
        >
            <form id="edit-screen-name-form" onSubmit={handleSave} class="acct-stack">
                {error && (
                    <div role="alert" class="acct-alert acct-alert--error">
                        <Icon name="alert" size={16} />
                        <span>{error}</span>
                    </div>
                )}

                <Field
                    label={<>Your Stage / Screen Name <span class="acct-required">*</span></>}
                    htmlFor="input-screen-name"
                    hint="The KJ and audience see this when you're up next!"
                >
                    <input
                        ref={inputRef}
                        id="input-screen-name"
                        type="text"
                        class="ui-field__control"
                        maxLength={50}
                        value={nameInput}
                        onInput={(e) => setNameInput(e.target.value)}
                        placeholder="e.g. Rockin Sarah or Dave The Wave"
                        required
                    />
                </Field>
            </form>
        </Sheet>
    )
}
