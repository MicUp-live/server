import { useState, useEffect, useId } from 'preact/hooks'
import { api } from '../api/client'
import { showToast } from './Toast'
import { Spinner } from './Spinner'
import { Button, Icon, Sheet } from './ui/index.js'
import {
    ALL_DEVELOPER_SCOPES,
    PAT_PRESETS,
    getPresetById,
} from './developerKeyPresets.js'
import './AccountDialogs.css'

export function DeveloperKeysModal({ isOpen, onClose, initialPreset = 'hoster', onOpenSongbookSync = null }) {
    const [developerKeys, setDeveloperKeys] = useState([])
    const [loading, setLoading] = useState(true)
    const [selectedPreset, setSelectedPreset] = useState(initialPreset)
    const [selectedScopes, setSelectedScopes] = useState(() => [...getPresetById(initialPreset).scopes])
    const [newKeyName, setNewKeyName] = useState(() => getPresetById(initialPreset).defaultName)
    const [creating, setCreating] = useState(false)
    const [createdKey, setCreatedKey] = useState(null)
    const [revokingId, setRevokingId] = useState(null)
    const [error, setError] = useState('')

    const keyNameId = useId()
    const scopePrefixId = useId()

    const applyPreset = (presetId) => {
        const preset = getPresetById(presetId)
        setSelectedPreset(preset.id)
        setSelectedScopes([...preset.scopes])
        setNewKeyName((current) => {
            const trimmed = current.trim()
            const isDefaultPresetName = !trimmed || PAT_PRESETS.some((p) => p.defaultName === trimmed)
            return isDefaultPresetName ? preset.defaultName : current
        })
    }

    const toggleScope = (scopeId) => {
        setSelectedPreset('custom')
        setSelectedScopes((prev) =>
            prev.includes(scopeId)
                ? prev.filter((s) => s !== scopeId)
                : [...prev, scopeId]
        )
    }

    const loadKeys = async () => {
        setLoading(true)
        setError('')
        try {
            const keys = await api.get('/api-keys')
            setDeveloperKeys(Array.isArray(keys) ? keys : [])
        } catch (err) {
            setError(err.message || 'Failed to load developer keys')
        } finally {
            setLoading(false)
        }
    }

    useEffect(() => {
        if (isOpen) {
            applyPreset(initialPreset)
            void loadKeys()
        } else {
            setCreatedKey(null)
        }
    }, [isOpen, initialPreset])

    const handleCreateKey = async (e) => {
        e.preventDefault()
        const name = newKeyName.trim()
        if (!name || creating) return
        if (selectedScopes.length === 0) {
            setError('Select at least one scope for this key.')
            return
        }

        setError('')
        setCreating(true)
        try {
            const res = await api.post('/api-keys', {
                name,
                scopes: selectedScopes,
            })
            if (res && res.raw_key) {
                setCreatedKey(res)
                setDeveloperKeys(prev => [res, ...prev.filter(k => k.id !== res.id)])
                showToast('Developer API key created! Copy it now.')
            }
        } catch (err) {
            setError(err.message || 'Failed to create developer key')
            showToast(err.message || 'Failed to create developer key', 'error')
        } finally {
            setCreating(false)
        }
    }

    const handleRevokeKey = async (key) => {
        if (!key?.id || revokingId) return
        if (!confirm(`Revoke developer key "${key.name}"? Any external application or script using this key will lose access immediately.`)) {
            return
        }

        setRevokingId(key.id)
        try {
            await api.delete(`/api-keys/${key.id}`)
            setDeveloperKeys(prev => prev.filter(k => k.id !== key.id))
            if (createdKey?.id === key.id) {
                setCreatedKey(null)
            }
            showToast('Developer key revoked')
        } catch (err) {
            showToast(err.message || 'Failed to revoke key', 'error')
        } finally {
            setRevokingId(null)
        }
    }

    const formatDate = (isoStr) => {
        if (!isoStr || isoStr.startsWith('0001-01-01')) return 'Never'
        try {
            const d = new Date(isoStr)
            return d.toLocaleDateString(undefined, {
                month: 'short',
                day: 'numeric',
                year: 'numeric',
            })
        } catch {
            return isoStr
        }
    }

    const copyToClipboard = (value, label) => {
        if (!value || !navigator.clipboard?.writeText) {
            showToast(`Copy ${label} manually`, 'error')
            return
        }
        navigator.clipboard.writeText(value)
            .then(() => showToast(`Copied ${label}!`))
            .catch(() => showToast(`Failed to copy ${label}`, 'error'))
    }

    const baseUrl = `${typeof window !== 'undefined' ? window.location.origin : 'https://micup.live'}/api/v1`

    return (
        <Sheet
            open={isOpen}
            onClose={onClose}
            size="md"
            labelledBy="developer-keys-modal-title"
            title="Developer API Keys"
            subtitle="Account-scoped Personal Access Tokens for MicUp Hoster and integrations"
            footer={
                <div class="acct-footer-split">
                    <div class="acct-footer-links">
                        <a
                            href="/docs/help/developer-api.html"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="acct-link"
                        >
                            <Icon name="book" size={14} />
                            <span>API Docs</span>
                        </a>
                        <span class="acct-hint">•</span>
                        <a
                            href="/swagger.html"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="acct-link"
                        >
                            <Icon name="external" size={14} />
                            <span>Swagger UI</span>
                        </a>
                    </div>
                    <Button variant="secondary" size="sm" onClick={onClose}>
                        Done
                    </Button>
                </div>
            }
        >
            <div class="acct-stack">
                {/* Base URL Row */}
                <div class="acct-code-row">
                    <span class="acct-code-row__label">
                        <strong>API Base URL:</strong>{' '}
                        <code class="acct-code">{baseUrl}</code>
                    </span>
                    <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        icon="copy"
                        onClick={() => copyToClipboard(baseUrl, 'API Base URL')}
                    >
                        Copy URL
                    </Button>
                </div>

                {/* Preset Picker */}
                <fieldset class="acct-fieldset">
                    <legend class="acct-legend">Quick Presets</legend>
                    <div class="acct-preset-list" role="group" aria-label="Token scope presets">
                        {PAT_PRESETS.map((preset) => {
                            const active = selectedPreset === preset.id
                            return (
                                <button
                                    key={preset.id}
                                    type="button"
                                    aria-pressed={active}
                                    class={`acct-preset-btn ${active ? 'is-active' : ''}`}
                                    onClick={() => applyPreset(preset.id)}
                                >
                                    <span class="acct-preset-btn__title">{preset.title}</span>
                                    <span class="acct-preset-btn__desc">{preset.desc}</span>
                                </button>
                            )
                        })}
                    </div>
                </fieldset>

                {/* Short "Sync from Local Library" flow link */}
                <div class="acct-sync-callout">
                    <div class="acct-sync-callout__copy">
                        <strong>Sync from Local Library (MicUp Hoster):</strong>{' '}
                        Paste your API Base URL and token in MicUp Hoster → Settings → Cloud Sync to push local karaoke folders or pull a songbook onto a secondary booth laptop.
                    </div>
                    {onOpenSongbookSync ? (
                        <Button type="button" variant="secondary" size="sm" onClick={onOpenSongbookSync}>
                            Open Songbook Sync
                        </Button>
                    ) : (
                        <a href="/kj/songbooks" class="acct-link" onClick={onClose}>
                            <span>Sync from Local Library →</span>
                        </a>
                    )}
                </div>

                {/* Create New Key Form */}
                <form onSubmit={handleCreateKey} class="acct-stack acct-stack--sm">
                    <fieldset class="acct-fieldset">
                        <legend class="acct-legend">Token Scopes ({selectedScopes.length} selected)</legend>
                        <div class="acct-scope-grid">
                            {ALL_DEVELOPER_SCOPES.map((scope) => {
                                const cbId = `${scopePrefixId}-${scope.id}`
                                const checked = selectedScopes.includes(scope.id)
                                return (
                                    <div key={scope.id} class="acct-scope-item">
                                        <input
                                            type="checkbox"
                                            id={cbId}
                                            name="scopes"
                                            value={scope.id}
                                            checked={checked}
                                            onChange={() => toggleScope(scope.id)}
                                            disabled={creating}
                                        />
                                        <label htmlFor={cbId} class="acct-scope-item__label">
                                            <code class="acct-scope-item__code">{scope.label}</code>
                                            <span class="acct-scope-item__desc">{scope.desc}</span>
                                        </label>
                                    </div>
                                )
                            })}
                        </div>
                    </fieldset>

                    <div class="acct-stack acct-stack--xs">
                        <label htmlFor={keyNameId} class="acct-legend">Key Name</label>
                        <div class="acct-inline-form">
                            <input
                                id={keyNameId}
                                name="key_name"
                                type="text"
                                value={newKeyName}
                                onInput={(e) => setNewKeyName(e.target.value)}
                                placeholder="e.g. MicUp Hoster (Desktop), Stage Deck 1"
                                class="ui-field__control"
                                disabled={creating}
                                required
                            />
                            <Button
                                type="submit"
                                disabled={creating || !newKeyName.trim() || selectedScopes.length === 0}
                                variant="primary"
                                size="md"
                            >
                                {creating ? <Spinner size="sm" /> : '+ Generate Key'}
                            </Button>
                        </div>
                    </div>
                </form>

                {error && (
                    <div role="alert" class="acct-alert acct-alert--error">
                        <Icon name="alert" size={16} />
                        <span>{error}</span>
                    </div>
                )}

                {/* One-time Raw Key Alert Banner */}
                {createdKey && createdKey.raw_key && (
                    <div class="acct-banner-box" role="status" aria-live="polite">
                        <div class="acct-banner-box__head">
                            <span class="acct-banner-box__title">
                                <Icon name="alert" size={16} />
                                <span>Secret Key Generated — Copy it now!</span>
                            </span>
                            <button
                                type="button"
                                onClick={() => setCreatedKey(null)}
                                class="acct-icon-close"
                                title="Dismiss"
                                aria-label="Dismiss"
                            >
                                <Icon name="x" size={14} />
                            </button>
                        </div>
                        <p class="acct-hint">
                            For security, the raw token for <strong>"{createdKey.name}"</strong> will <strong>never be shown again</strong>. Copy and save it securely now:
                        </p>
                        <div class="acct-code-row">
                            <code class="acct-code">{createdKey.raw_key}</code>
                            <Button
                                type="button"
                                variant="primary"
                                size="sm"
                                icon="copy"
                                onClick={() => copyToClipboard(createdKey.raw_key, 'Raw Secret Key')}
                            >
                                Copy Secret
                            </Button>
                        </div>
                    </div>
                )}

                {/* Key List Header */}
                <div class="acct-section-label">
                    Active Personal Access Tokens ({developerKeys.length})
                </div>

                {/* Key List */}
                {loading ? (
                    <div class="acct-center-state">
                        <Spinner size="md" label="Loading API keys..." />
                    </div>
                ) : developerKeys.length === 0 ? (
                    <div class="acct-empty-box">
                        No developer keys created yet. Select a preset above and generate one to connect MicUp Hoster or automation tools.
                    </div>
                ) : (
                    <div class="acct-stack acct-stack--xs">
                        {developerKeys.map((k) => (
                            <div key={k.id} class="acct-list-row">
                                <div class="acct-list-row__meta">
                                    <div class="acct-list-row__title-row">
                                        <strong class="acct-list-row__title">{k.name}</strong>
                                        <span class="acct-list-row__prefix">
                                            {k.key_prefix ? `${k.key_prefix}...` : 'mk_live_...'}
                                        </span>
                                    </div>
                                    <div class="acct-list-row__sub">
                                        Created {formatDate(k.created_at)} • Last used: {formatDate(k.last_used_at)}
                                    </div>
                                    {Array.isArray(k.scopes) && k.scopes.length > 0 && (
                                        <div class="acct-list-row__sub">
                                            Scopes: {k.scopes.join(', ')}
                                        </div>
                                    )}
                                </div>
                                <Button
                                    type="button"
                                    variant="danger"
                                    size="sm"
                                    disabled={revokingId === k.id}
                                    onClick={() => handleRevokeKey(k)}
                                >
                                    {revokingId === k.id ? '...' : 'Revoke'}
                                </Button>
                            </div>
                        ))}
                    </div>
                )}
            </div>
        </Sheet>
    )
}
