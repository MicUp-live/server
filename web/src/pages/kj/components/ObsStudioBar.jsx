import { useState, useEffect, useRef } from 'preact/hooks'
import { Badge } from '../../../components/ui/Badge.jsx'
import { Button } from '../../../components/ui/Button.jsx'
import { Icon } from '../../../components/ui/Icon.jsx'
import {
    ObsStudioController,
    clearObsConfig,
    loadObsConfig,
    saveObsConfig,
    validateObsUrl,
} from '../obs/obsController.js'
import './ObsStudioBar.css'

const STATUS_BADGE = {
    connected: { tone: 'live', label: 'Connected' },
    connecting: { tone: 'warning', label: 'Connecting' },
    error: { tone: 'error', label: 'Error' },
    disconnected: { tone: 'neutral', label: 'Disconnected' },
}

export function ObsStudioBar({ defaultOpen = false, onOpenObsUrls }) {
    const [config, setConfig] = useState(() => {
        const saved = loadObsConfig()
        return { ...saved, panelOpen: saved.panelOpen || defaultOpen }
    })
    const [obsState, setObsState] = useState({
        status: 'disconnected',
        error: '',
        warning: '',
        studioModeEnabled: false,
        programScene: '',
        previewScene: '',
        lastDeck: 'deckA',
        transitioning: false,
    })
    const [editing, setEditing] = useState(false)

    const controllerRef = useRef(null)
    if (!controllerRef.current) {
        controllerRef.current = new ObsStudioController({
            config,
            onChange: setObsState,
        })
    }

    useEffect(() => {
        const ctrl = controllerRef.current
        if (config.autoConnect) {
            void ctrl.connect(config)
        }
        return () => {
            void ctrl.disconnect({ silent: true })
        }
    }, [])

    const updateConfig = (patch) => {
        setConfig((prev) => {
            const next = saveObsConfig({ ...prev, ...patch })
            controllerRef.current?.setConfig(next)
            return next
        })
    }

    const handleConnect = async (e) => {
        e?.preventDefault?.()
        const saved = saveObsConfig({ ...config, autoConnect: true })
        setConfig(saved)
        const ok = await controllerRef.current.connect(saved)
        if (ok) setEditing(false)
    }

    const handleDisconnect = async () => {
        updateConfig({ autoConnect: false })
        await controllerRef.current.disconnect()
    }

    const handleReset = async () => {
        await controllerRef.current.disconnect()
        const reset = clearObsConfig()
        setConfig({ ...reset, panelOpen: true })
        setEditing(true)
    }

    const isConnected = obsState.status === 'connected'
    const isConnecting = obsState.status === 'connecting'
    const statusBadge = STATUS_BADGE[obsState.status] || STATUS_BADGE.disconnected
    const nextDeckKey = controllerRef.current.getNextDeckKey()
    const nextDeckLabel = nextDeckKey === 'deckB' && controllerRef.current.hasDeckB()
        ? config.deckBScene
        : (config.deckAScene || 'Deck A')
    const onStage = controllerRef.current.isOnStage()
    const urlCheck = validateObsUrl(config.url)

    return (
        <details
            class="obs-dock-bar"
            open={config.panelOpen}
            onToggle={(e) => {
                const open = Boolean(e.currentTarget.open)
                if (open !== config.panelOpen) {
                    updateConfig({ panelOpen: open })
                }
            }}
            data-testid="obs-studio-bar"
        >
            <summary class="obs-dock-summary">
                <span class="obs-dock-summary-left">
                    <Icon name="chevronRight" size={14} class="obs-dock-chevron" />
                    <span class={`obs-dock-led obs-dock-led--${obsState.status}`} aria-hidden="true" />
                    <span class="obs-dock-title">OBS Studio</span>
                </span>
                <span class="obs-dock-summary-pills">
                    {isConnected && obsState.programScene && (
                        <Badge tone={onStage ? 'accent' : 'live'}>
                            LIVE {obsState.programScene}
                        </Badge>
                    )}
                    {!isConnected && <Badge tone={statusBadge.tone}>{statusBadge.label}</Badge>}
                </span>
            </summary>

            <div class="obs-dock-body">
                {obsState.error && (
                    <div class="obs-dock-alert obs-dock-alert--error" role="alert">
                        {obsState.error}
                    </div>
                )}

                {(obsState.warning || urlCheck.warning) && (
                    <div class="obs-dock-alert obs-dock-alert--warning" role="status">
                        {obsState.warning || urlCheck.warning}
                    </div>
                )}

                {isConnected && !editing ? (
                    <>
                        <div class="obs-dock-scenes">
                            <div class="obs-dock-scene-pill">
                                <span class="obs-dock-scene-label">Program (Live)</span>
                                <span class="obs-dock-scene-name">{obsState.programScene || '—'}</span>
                            </div>
                            <div class="obs-dock-scene-pill">
                                <span class="obs-dock-scene-label">
                                    {obsState.studioModeEnabled ? 'Preview (Cued)' : 'Studio Mode'}
                                </span>
                                <span class="obs-dock-scene-name">
                                    {obsState.studioModeEnabled ? (obsState.previewScene || '—') : 'Disabled in OBS'}
                                </span>
                            </div>
                        </div>

                        <div class="obs-dock-actions">
                            <Button
                                variant={onStage ? 'go' : 'secondary'}
                                size="sm"
                                icon="play"
                                disabled={obsState.transitioning}
                                onClick={() => void controllerRef.current.goLive()}
                            >
                                {obsState.transitioning ? 'Switching…' : `Go Live · ${nextDeckLabel}`}
                            </Button>
                            <Button
                                variant={onStage ? 'secondary' : 'primary'}
                                size="sm"
                                icon="tv"
                                disabled={obsState.transitioning || onStage}
                                onClick={() => void controllerRef.current.backToStage()}
                            >
                                Back to Stage
                            </Button>
                        </div>

                        {obsState.studioModeEnabled && (
                            <div class="obs-dock-cue-row">
                                <span class="obs-dock-cue-label">Cue</span>
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    disabled={obsState.transitioning || !config.deckAScene}
                                    onClick={() => void controllerRef.current.cueDeck('deckA')}
                                >
                                    {config.deckAScene || 'Deck A'}
                                </Button>
                                {controllerRef.current.hasDeckB() && (
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        disabled={obsState.transitioning}
                                        onClick={() => void controllerRef.current.cueDeck('deckB')}
                                    >
                                        {config.deckBScene}
                                    </Button>
                                )}
                            </div>
                        )}

                        <div class="obs-dock-footer-links">
                            <div class="obs-dock-cue-row">
                                <Button variant="ghost" size="sm" icon="settings" onClick={() => setEditing(true)}>
                                    Configure
                                </Button>
                                <Button variant="ghost" size="sm" onClick={() => void handleDisconnect()}>
                                    Disconnect
                                </Button>
                            </div>
                            <div class="obs-dock-cue-row">
                                {onOpenObsUrls && (
                                    <Button variant="ghost" size="sm" icon="link" onClick={onOpenObsUrls}>
                                        URLs
                                    </Button>
                                )}
                                <a
                                    href="/docs/help/obs-studio.html"
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    class="obs-dock-help-link"
                                    data-native
                                >
                                    OBS Guide
                                </a>
                            </div>
                        </div>
                    </>
                ) : (
                    <form class="obs-dock-form" onSubmit={handleConnect}>
                        <div class="obs-dock-grid">
                            <div class="obs-dock-field">
                                <label htmlFor="obs-ws-url">WebSocket URL</label>
                                <input
                                    id="obs-ws-url"
                                    type="text"
                                    value={config.url}
                                    onInput={(e) => updateConfig({ url: e.currentTarget.value })}
                                    placeholder="ws://127.0.0.1:4455"
                                />
                            </div>
                            <div class="obs-dock-field">
                                <label htmlFor="obs-ws-pass">Password (if enabled)</label>
                                <input
                                    id="obs-ws-pass"
                                    type="password"
                                    value={config.password}
                                    onInput={(e) => updateConfig({ password: e.currentTarget.value })}
                                    placeholder="Optional"
                                />
                            </div>
                        </div>

                        <div class="obs-dock-grid">
                            <div class="obs-dock-field">
                                <label htmlFor="obs-scene-stage">Stage Scene</label>
                                <input
                                    id="obs-scene-stage"
                                    type="text"
                                    value={config.stageScene}
                                    onInput={(e) => updateConfig({ stageScene: e.currentTarget.value })}
                                    placeholder="Stage"
                                />
                            </div>
                            <div class="obs-dock-field">
                                <label htmlFor="obs-scene-decka">Deck A Scene</label>
                                <input
                                    id="obs-scene-decka"
                                    type="text"
                                    value={config.deckAScene}
                                    onInput={(e) => updateConfig({ deckAScene: e.currentTarget.value })}
                                    placeholder="Deck A"
                                />
                            </div>
                            <div class="obs-dock-field">
                                <label htmlFor="obs-scene-deckb">Deck B Scene (optional)</label>
                                <input
                                    id="obs-scene-deckb"
                                    type="text"
                                    value={config.deckBScene}
                                    onInput={(e) => updateConfig({ deckBScene: e.currentTarget.value })}
                                    placeholder="Deck B"
                                />
                            </div>
                        </div>

                        <div class="obs-dock-grid">
                            <div class="obs-dock-field">
                                <label htmlFor="obs-media-a">Deck A Media Source (optional)</label>
                                <input
                                    id="obs-media-a"
                                    type="text"
                                    value={config.deckAMediaInput}
                                    onInput={(e) => updateConfig({ deckAMediaInput: e.currentTarget.value })}
                                    placeholder="Leave blank for Window Capture"
                                />
                            </div>
                            <div class="obs-dock-field">
                                <label htmlFor="obs-media-b">Deck B Media Source (optional)</label>
                                <input
                                    id="obs-media-b"
                                    type="text"
                                    value={config.deckBMediaInput}
                                    onInput={(e) => updateConfig({ deckBMediaInput: e.currentTarget.value })}
                                    placeholder="Leave blank for Window Capture"
                                />
                            </div>
                        </div>

                        <label class="obs-dock-check">
                            <input
                                type="checkbox"
                                checked={config.autoReturnOnMediaEnd}
                                onChange={(e) => updateConfig({ autoReturnOnMediaEnd: e.currentTarget.checked })}
                            />
                            <span>Auto-return to Stage when deck media ends (OBS Media/VLC Sources only)</span>
                        </label>

                        <div class="obs-dock-footer-links">
                            <div class="obs-dock-cue-row">
                                <Button type="submit" variant="go" size="sm" disabled={isConnecting}>
                                    {isConnecting ? 'Connecting…' : (isConnected ? 'Save & Reconnect' : 'Connect OBS')}
                                </Button>
                                {isConnected && (
                                    <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(false)}>
                                        Cancel
                                    </Button>
                                )}
                                <Button type="button" variant="ghost" size="sm" onClick={() => void handleReset()}>
                                    Reset
                                </Button>
                            </div>
                            <a
                                href="/docs/help/obs-studio.html"
                                target="_blank"
                                rel="noopener noreferrer"
                                class="obs-dock-help-link"
                                data-native
                            >
                                OBS Setup Guide
                            </a>
                        </div>
                    </form>
                )}
            </div>
        </details>
    )
}
