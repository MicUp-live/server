import { useState, useEffect } from 'preact/hooks'
import { api } from '../api/client'
import { showToast } from './Toast'
import { Spinner } from './Spinner'
import { Button, Icon, Sheet } from './ui/index.js'
import './AccountDialogs.css'

export function DeveloperKeysModal({ isOpen, onClose }) {
    const [developerKeys, setDeveloperKeys] = useState([])
    const [loading, setLoading] = useState(true)
    const [newKeyName, setNewKeyName] = useState('')
    const [creating, setCreating] = useState(false)
    const [createdKey, setCreatedKey] = useState(null)
    const [revokingId, setRevokingId] = useState(null)
    const [error, setError] = useState('')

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
            void loadKeys()
        }
    }, [isOpen])

    const handleCreateKey = async (e) => {
        e.preventDefault()
        const name = newKeyName.trim()
        if (!name || creating) return

        setError('')
        setCreating(true)
        try {
            const res = await api.post('/api-keys', {
                name,
                // The standard hoster integration needs the complete route
                // scope set, including event controls and catalog imports.
                scopes: ['events:read', 'events:write', 'requests:read', 'requests:write', 'catalogs:write'],
            })
            if (res && res.raw_key) {
                setCreatedKey(res)
                setNewKeyName('')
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

    const baseUrl = `${typeof window !== 'undefined' ? window.location.origin : 'https://micup.live'}/api/v1`

    return (
        <Sheet
            open={isOpen}
            onClose={onClose}
            size="md"
            labelledBy="developer-keys-modal-title"
            title="Developer API Keys"
            subtitle="Account-scoped Personal Access Tokens for desktop tools and integrations"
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
                        variant="secondary"
                        size="sm"
                        icon="copy"
                        onClick={() => {
                            void navigator.clipboard.writeText(baseUrl)
                            showToast('Copied API Base URL!')
                        }}
                    >
                        Copy URL
                    </Button>
                </div>

                {/* Create New Key Form */}
                <p class="acct-hint">
                    New keys include event reads and controls, queue reads and mutations, and catalog/import access. Scope-restricted integrations can request a smaller set through the API.
                </p>
                <form onSubmit={handleCreateKey} class="acct-inline-form">
                    <input
                        type="text"
                        value={newKeyName}
                        onInput={(e) => setNewKeyName(e.target.value)}
                        placeholder="Key name (e.g. Stage Deck 1, OBS Overlay, Studio Script)"
                        class="ui-field__control"
                        disabled={creating}
                        autoFocus
                    />
                    <Button
                        type="submit"
                        disabled={creating || !newKeyName.trim()}
                        variant="primary"
                        size="md"
                    >
                        {creating ? <Spinner size="sm" /> : '+ Generate Key'}
                    </Button>
                </form>

                {error && (
                    <div role="alert" class="acct-alert acct-alert--error">
                        <Icon name="alert" size={16} />
                        <span>{error}</span>
                    </div>
                )}

                {/* One-time Raw Key Alert Banner */}
                {createdKey && createdKey.raw_key && (
                    <div class="acct-banner-box">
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
                                variant="primary"
                                size="sm"
                                icon="copy"
                                onClick={() => {
                                    void navigator.clipboard.writeText(createdKey.raw_key)
                                    showToast('Copied Raw Secret Key!')
                                }}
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
                        No developer keys created yet. Generate one above to connect desktop hosters or automation tools.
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
