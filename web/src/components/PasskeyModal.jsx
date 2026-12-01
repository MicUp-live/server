import { useState, useEffect, useRef } from 'preact/hooks'
import { listPasskeys, registerPasskey, deletePasskey, isHost } from '../auth/store'
import { isPasskeySupported } from '../utils/webauthn'
import { showToast } from './Toast'
import { Spinner } from './Spinner'
import { Button, Field, Icon, Sheet } from './ui/index.js'
import './AccountDialogs.css'

export function PasskeyModal({ isOpen, onClose }) {
    const supported = isPasskeySupported()
    const [passkeys, setPasskeys] = useState([])
    const [loading, setLoading] = useState(true)
    const [adding, setAdding] = useState(false)
    const [newDeviceName, setNewDeviceName] = useState('')
    const [showAddForm, setShowAddForm] = useState(false)
    const [error, setError] = useState('')
    const deviceNameInputRef = useRef(null)

    useEffect(() => {
        if (showAddForm) {
            deviceNameInputRef.current?.focus()
        }
    }, [showAddForm])

    const loadKeys = async () => {
        setLoading(true)
        setError('')
        try {
            const keys = await listPasskeys()
            setPasskeys(keys || [])
        } catch (err) {
            setError(err.message || 'Failed to load passkeys')
        } finally {
            setLoading(false)
        }
    }

    useEffect(() => {
        if (!isOpen) return
        void loadKeys()
    }, [isOpen])

    const handleAddPasskey = async (e) => {
        e.preventDefault()
        if (!supported) {
            setError('Passkeys are not supported in this browser.')
            return
        }

        setError('')
        setAdding(true)
        try {
            const friendlyName = newDeviceName.trim() || (isHost.value ? 'KJ Host Passkey' : 'Singer Device')
            await registerPasskey({
                friendlyName,
                isHost: isHost.value,
            })
            showToast('Passkey added successfully!')
            setNewDeviceName('')
            setShowAddForm(false)
            await loadKeys()
        } catch (err) {
            setError(err.message || 'Failed to add passkey')
        } finally {
            setAdding(false)
        }
    }

    const handleDeletePasskey = async (id, name) => {
        if (!confirm(`Revoke passkey "${name || 'Passkey'}"? You will not be able to use it to sign in.`)) {
            return
        }

        try {
            await deletePasskey(id)
            showToast('Passkey revoked')
            await loadKeys()
        } catch (err) {
            setError(err.message || 'Failed to revoke passkey')
        }
    }

    const formatDate = (isoStr) => {
        if (!isoStr) return 'Never'
        try {
            const d = new Date(isoStr)
            return d.toLocaleDateString(undefined, {
                month: 'short',
                day: 'numeric',
                year: 'numeric',
                hour: '2-digit',
                minute: '2-digit',
            })
        } catch {
            return isoStr
        }
    }

    return (
        <Sheet
            open={isOpen}
            onClose={onClose}
            size="md"
            labelledBy="passkey-modal-title"
            title="Passkeys & Biometrics"
            subtitle="Passwordless sign-in with Touch ID, Face ID, or Windows Hello"
        >
            <div class="acct-stack">
                {error && (
                    <div role="alert" class="acct-alert acct-alert--error">
                        <Icon name="alert" size={16} />
                        <span>{error}</span>
                    </div>
                )}

                {!supported && (
                    <div class="acct-alert acct-alert--warning">
                        <Icon name="alert" size={16} />
                        <span>Passkeys are not supported or are disabled in this browser. Please use Chrome, Safari, Edge, or modern Firefox.</span>
                    </div>
                )}

                {loading ? (
                    <div class="acct-center-state">
                        <Spinner size="md" />
                        <p class="acct-center-state__text">Loading passkeys...</p>
                    </div>
                ) : (
                    <div class="acct-stack">
                        {passkeys.length === 0 ? (
                            <div class="acct-empty-box">
                                <div class="acct-empty-box__icon">
                                    <Icon name="lock" size={28} />
                                </div>
                                <p class="acct-empty-box__title">No Passkeys Registered</p>
                                <p class="acct-hint">
                                    Add a passkey to sign in instantly without typing your password.
                                </p>
                            </div>
                        ) : (
                            <div class="acct-stack acct-stack--sm">
                                {passkeys.map((pk) => (
                                    <div key={pk.id} class="acct-list-row">
                                        <div class="acct-list-row__main">
                                            <Icon name="key" size={18} />
                                            <div class="acct-list-row__meta">
                                                <div class="acct-list-row__title">
                                                    {pk.friendly_name || 'Passkey Device'}
                                                </div>
                                                <div class="acct-list-row__sub">
                                                    Added {formatDate(pk.created_at)} • Last used {formatDate(pk.last_used_at)}
                                                </div>
                                            </div>
                                        </div>
                                        <Button
                                            variant="danger"
                                            size="sm"
                                            onClick={() => handleDeletePasskey(pk.id, pk.friendly_name)}
                                            title="Revoke passkey"
                                        >
                                            Revoke
                                        </Button>
                                    </div>
                                ))}
                            </div>
                        )}

                        {showAddForm ? (
                            <form onSubmit={handleAddPasskey} class="acct-add-card">
                                <Field
                                    label='Passkey Name (e.g. "MacBook Touch ID", "iPhone 15")'
                                    htmlFor="passkey-device-name"
                                >
                                    <input
                                        ref={deviceNameInputRef}
                                        type="text"
                                        id="passkey-device-name"
                                        class="ui-field__control"
                                        placeholder="Device or key name"
                                        value={newDeviceName}
                                        onInput={(e) => setNewDeviceName(e.target.value)}
                                        maxLength={50}
                                    />
                                </Field>
                                <div class="acct-row-actions">
                                    <Button
                                        variant="secondary"
                                        size="sm"
                                        onClick={() => setShowAddForm(false)}
                                        disabled={adding}
                                    >
                                        Cancel
                                    </Button>
                                    <Button
                                        type="submit"
                                        variant="primary"
                                        size="sm"
                                        disabled={adding || !supported}
                                    >
                                        {adding ? 'Prompting Biometrics...' : 'Register Passkey'}
                                    </Button>
                                </div>
                            </form>
                        ) : (
                            <Button
                                variant="primary"
                                block
                                icon="plus"
                                onClick={() => setShowAddForm(true)}
                                disabled={!supported}
                            >
                                Add Passkey for This Device
                            </Button>
                        )}
                    </div>
                )}
            </div>
        </Sheet>
    )
}
