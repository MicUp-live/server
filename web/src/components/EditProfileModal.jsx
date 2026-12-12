import { useState, useEffect, useRef } from 'preact/hooks'
import { user, saveAccountChanges, changesCredentials, exportUserData } from '../auth/store'
import { showToast } from './Toast'
import { Spinner } from './Spinner'
import { ErrorBanner } from './Banner'
import { DeleteAccountModal } from './DeleteAccountModal'
import { Button, Field, Icon, Sheet } from './ui/index.js'
import './AccountDialogs.css'

export function EditProfileModal({ isOpen, onClose }) {
    const currentUser = user.value
    const [displayName, setDisplayName] = useState(currentUser?.display_name || '')
    const [email, setEmail] = useState(currentUser?.email || '')
    const [isHostRole, setIsHostRole] = useState(!!currentUser?.is_host)
    const [newPassword, setNewPassword] = useState('')
    const [confirmPassword, setConfirmPassword] = useState('')
    const [currentPassword, setCurrentPassword] = useState('')
    const [savingPassword, setSavingPassword] = useState(false)
    const [saving, setSaving] = useState(false)
    const [exporting, setExporting] = useState(false)
    const [isDeleteModalOpen, setIsDeleteModalOpen] = useState(false)
    const [error, setError] = useState('')
    const [passwordError, setPasswordError] = useState('')
    const displayNameRef = useRef(null)

    useEffect(() => {
        if (!isOpen) return
        setDisplayName(currentUser?.display_name || '')
        setEmail(currentUser?.email || '')
        setIsHostRole(!!currentUser?.is_host)
        setError('')
        setPasswordError('')
        setNewPassword('')
        setConfirmPassword('')
        setCurrentPassword('')
        setExporting(false)
        setIsDeleteModalOpen(false)
        displayNameRef.current?.focus()
    }, [isOpen, currentUser])

    const handleExportData = async () => {
        setExporting(true)
        try {
            await exportUserData()
            showToast('Personal data archive downloaded!')
        } catch (err) {
            showToast(err.message || 'Failed to export personal data', 'error')
        } finally {
            setExporting(false)
        }
    }

    const handleSave = async (e) => {
        e.preventDefault()
        const trimmedName = displayName.trim()
        const trimmedEmail = email.trim()

        if (!trimmedName) {
            setError('Display name cannot be empty.')
            return
        }

        if (trimmedEmail && !trimmedEmail.includes('@')) {
            setError('Please enter a valid email address.')
            return
        }

        setError('')
        setSaving(true)
        try {
            await saveAccountChanges({
                displayName: trimmedName,
                email: trimmedEmail || undefined,
                isHost: isHostRole,
            }, { currentPassword })
            if (typeof window !== 'undefined') {
                localStorage.setItem('micup_singer_name', trimmedName)
                window.dispatchEvent(new CustomEvent('micup_screen_name_changed', { detail: trimmedName }))
            }
            showToast('Profile & screen name updated!')
            onClose()
        } catch (err) {
            setError(err.message || 'Failed to update profile')
        } finally {
            setSaving(false)
        }
    }

    const handlePasswordSave = async (e) => {
        e.preventDefault()
        setPasswordError('')
        if (newPassword.length < 8) {
            setPasswordError('Password must be at least 8 characters.')
            return
        }
        if (newPassword !== confirmPassword) {
            setPasswordError('Passwords do not match.')
            return
        }
        setSavingPassword(true)
        try {
            await saveAccountChanges({ password: newPassword }, { currentPassword })
            showToast('Password updated! Other devices were signed out.')
            setNewPassword('')
            setConfirmPassword('')
            setCurrentPassword('')
        } catch (err) {
            setPasswordError(err.message || 'Failed to update password')
        } finally {
            setSavingPassword(false)
        }
    }

    const needsConfirmation = changesCredentials({ email: email.trim() || undefined, password: newPassword })

    return (
        <>
        <Sheet
            open={isOpen}
            onClose={() => { if (!isDeleteModalOpen) onClose() }}
            size="md"
            labelledBy="edit-profile-modal-title"
            title="Edit Screen Name & Profile"
            subtitle="Update your screen name and contact email"
            footer={
                <>
                    <Button variant="secondary" onClick={onClose} disabled={saving}>
                        Cancel
                    </Button>
                    <Button
                        id="btn-save-profile"
                        type="submit"
                        form="edit-profile-form"
                        variant="primary"
                        disabled={saving}
                    >
                        {saving && <Spinner size="14px" />}
                        <span>{saving ? 'Saving...' : 'Save Changes'}</span>
                    </Button>
                </>
            }
        >
            <form id="edit-profile-form" onSubmit={handleSave} class="acct-stack">
                {error && <ErrorBanner message={error} />}

                <Field
                    label={<>Screen Name / Stage Name <span class="acct-required">*</span></>}
                    htmlFor="edit-display-name"
                    hint="Your public name shown on the TV stage screen and the live queue"
                >
                    <input
                        ref={displayNameRef}
                        id="edit-display-name"
                        type="text"
                        class="ui-field__control"
                        maxLength={50}
                        value={displayName}
                        onInput={(e) => setDisplayName(e.target.value)}
                        placeholder="Your screen name (e.g. KJ Dave or Sarah)"
                        required
                    />
                </Field>

                <Field
                    label="Email Address"
                    htmlFor="edit-email"
                    hint="Used for account sign in and critical alerts"
                >
                    <input
                        id="edit-email"
                        type="email"
                        class="ui-field__control"
                        maxLength={320}
                        value={email}
                        onInput={(e) => setEmail(e.target.value)}
                        placeholder="you@example.com"
                    />
                </Field>

                {needsConfirmation && (
                    <Field
                        label="Current Password"
                        htmlFor="edit-current-password"
                        hint="Changing your email or password signs out your other devices. If your account has a passkey, you can leave this blank to confirm with it instead."
                    >
                        <input
                            id="edit-current-password"
                            type="password"
                            class="ui-field__control"
                            autocomplete="current-password"
                            maxLength={128}
                            value={currentPassword}
                            onInput={(e) => setCurrentPassword(e.target.value)}
                            placeholder="Current password"
                        />
                    </Field>
                )}

                {/* Account Role / Mode Selector */}
                <fieldset class="acct-fieldset">
                    <legend class="acct-legend">Account Mode</legend>
                    <div class="acct-role-grid">
                        <button
                            type="button"
                            onClick={() => setIsHostRole(false)}
                            class={`acct-role-card ${!isHostRole ? 'is-singer-active' : ''}`.trim()}
                        >
                            <Icon name="music" size={20} />
                            <span class="acct-role-card__title">Singer</span>
                            <span class="acct-role-card__desc">Browse & request songs</span>
                        </button>
                        <button
                            type="button"
                            onClick={() => setIsHostRole(true)}
                            class={`acct-role-card ${isHostRole ? 'is-host-active' : ''}`.trim()}
                        >
                            <Icon name="mic" size={20} />
                            <span class="acct-role-card__title">KJ Host</span>
                            <span class="acct-role-card__desc">Host shows & live queue</span>
                        </button>
                    </div>
                    <p class="acct-hint">
                        You can switch back and forth anytime. Your library and events are always saved.
                    </p>
                </fieldset>

                {/* Password Section */}
                <div class="acct-divider-section acct-stack acct-stack--sm">
                    <h4 class="acct-section-heading">Password</h4>
                    <p class="acct-hint">
                        Set or change your password. Leave blank to keep using passkeys only.
                    </p>
                    {passwordError && <ErrorBanner message={passwordError} />}
                    <div class="acct-stack acct-stack--sm">
                        <input
                            id="edit-new-password"
                            type="password"
                            class="ui-field__control"
                            autocomplete="new-password"
                            maxLength={128}
                            placeholder="New password (min 8 characters)"
                            value={newPassword}
                            onInput={(e) => setNewPassword(e.target.value)}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter') {
                                    e.preventDefault()
                                    void handlePasswordSave(e)
                                }
                            }}
                        />
                        <input
                            id="edit-confirm-password"
                            type="password"
                            class="ui-field__control"
                            autocomplete="new-password"
                            maxLength={128}
                            placeholder="Confirm new password"
                            value={confirmPassword}
                            onInput={(e) => setConfirmPassword(e.target.value)}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter') {
                                    e.preventDefault()
                                    void handlePasswordSave(e)
                                }
                            }}
                        />
                        <div class="acct-row-actions">
                            <Button
                                id="btn-save-password"
                                variant="secondary"
                                size="sm"
                                icon={savingPassword ? undefined : 'lock'}
                                onClick={handlePasswordSave}
                                disabled={savingPassword || !newPassword}
                            >
                                {savingPassword && <Spinner size="12px" />}
                                <span>{savingPassword ? 'Saving...' : 'Set Password'}</span>
                            </Button>
                        </div>
                    </div>
                </div>

                {/* Data & Privacy Section */}
                <div class="acct-divider-section acct-stack acct-stack--sm">
                    <h4 class="acct-section-heading">Account Data & Privacy</h4>
                    <p class="acct-hint">
                        Download a copy of your information or permanently delete your account.
                    </p>

                    <div class="acct-stack acct-stack--sm">
                        <div class="acct-action-card">
                            <div>
                                <div class="acct-action-card__title">Download My Data</div>
                                <div class="acct-action-card__desc">
                                    Download all profile, songbook, and event records (JSON)
                                </div>
                            </div>
                            <Button
                                id="btn-export-data"
                                variant="secondary"
                                size="sm"
                                icon={exporting ? undefined : 'download'}
                                onClick={handleExportData}
                                disabled={exporting}
                            >
                                {exporting && <Spinner size="12px" />}
                                <span>{exporting ? 'Exporting...' : 'Download JSON'}</span>
                            </Button>
                        </div>

                        <div class="acct-action-card acct-action-card--danger">
                            <div>
                                <div class="acct-action-card__title">Delete Account</div>
                                <div class="acct-action-card__desc">
                                    Permanently delete your account and all associated data
                                </div>
                            </div>
                            <Button
                                id="btn-open-delete-account"
                                variant="danger"
                                size="sm"
                                onClick={() => setIsDeleteModalOpen(true)}
                            >
                                Delete Account
                            </Button>
                        </div>
                    </div>
                </div>
            </form>
        </Sheet>

        <DeleteAccountModal
            isOpen={isDeleteModalOpen}
            onClose={() => setIsDeleteModalOpen(false)}
        />
        </>
    )
}
