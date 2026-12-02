export const OBS_STORAGE_KEY = 'micup_obs_config_v1'

export const DEFAULT_OBS_CONFIG = Object.freeze({
    url: 'ws://127.0.0.1:4455',
    password: '',
    stageScene: 'Stage',
    deckAScene: 'Deck A',
    deckBScene: 'Deck B',
    deckAMediaInput: '',
    deckBMediaInput: '',
    autoReturnOnMediaEnd: false,
    autoConnect: false,
    panelOpen: false,
})

const LOCALHOST_NAMES = new Set(['127.0.0.1', 'localhost', '[::1]', '::1'])

export function normalizeObsConfig(raw = {}) {
    return {
        url: String(raw?.url ?? DEFAULT_OBS_CONFIG.url).trim() || DEFAULT_OBS_CONFIG.url,
        password: String(raw?.password ?? ''),
        stageScene: String(raw?.stageScene ?? DEFAULT_OBS_CONFIG.stageScene).trim(),
        deckAScene: String(raw?.deckAScene ?? DEFAULT_OBS_CONFIG.deckAScene).trim(),
        deckBScene: String(raw?.deckBScene ?? DEFAULT_OBS_CONFIG.deckBScene).trim(),
        deckAMediaInput: String(raw?.deckAMediaInput ?? '').trim(),
        deckBMediaInput: String(raw?.deckBMediaInput ?? '').trim(),
        autoReturnOnMediaEnd: Boolean(raw?.autoReturnOnMediaEnd),
        autoConnect: Boolean(raw?.autoConnect),
        panelOpen: Boolean(raw?.panelOpen),
    }
}

export function loadObsConfig() {
    try {
        if (typeof localStorage === 'undefined') return { ...DEFAULT_OBS_CONFIG }
        const raw = localStorage.getItem(OBS_STORAGE_KEY)
        if (!raw) return { ...DEFAULT_OBS_CONFIG }
        return normalizeObsConfig(JSON.parse(raw))
    } catch {
        return { ...DEFAULT_OBS_CONFIG }
    }
}

export function saveObsConfig(config) {
    const normalized = normalizeObsConfig(config)
    try {
        if (typeof localStorage !== 'undefined') {
            localStorage.setItem(OBS_STORAGE_KEY, JSON.stringify(normalized))
        }
    } catch {
        // Ignore storage quota or private browsing errors
    }
    return normalized
}

export function clearObsConfig() {
    try {
        if (typeof localStorage !== 'undefined') {
            localStorage.removeItem(OBS_STORAGE_KEY)
        }
    } catch {
        // Ignore storage errors
    }
    return { ...DEFAULT_OBS_CONFIG }
}

export function validateObsUrl(url, pageProtocol = typeof window !== 'undefined' ? window.location.protocol : 'https:') {
    const trimmed = String(url || '').trim()
    if (!trimmed) {
        return { ok: false, error: 'Enter an OBS WebSocket URL (e.g. ws://127.0.0.1:4455).', warning: '' }
    }
    let parsed
    try {
        parsed = new URL(trimmed)
    } catch {
        return { ok: false, error: 'Invalid WebSocket URL. Expected ws:// or wss://.', warning: '' }
    }
    if (parsed.protocol !== 'ws:' && parsed.protocol !== 'wss:') {
        return { ok: false, error: 'OBS WebSocket URL must start with ws:// or wss://.', warning: '' }
    }
    if (pageProtocol === 'https:' && parsed.protocol === 'ws:' && !LOCALHOST_NAMES.has(parsed.hostname)) {
        return {
            ok: true,
            error: '',
            warning: 'Browsers block insecure ws:// to non-localhost hosts from HTTPS pages. Use ws://127.0.0.1:4455 locally or wss:// over LAN.',
        }
    }
    return { ok: true, error: '', warning: '' }
}

async function defaultCreateClient() {
    const mod = await import('obs-websocket-js')
    const OBSWebSocket = mod.default || mod.OBSWebSocket
    return new OBSWebSocket()
}

export class ObsStudioController {
    constructor(options = {}) {
        this.createClient = options.createClient || defaultCreateClient
        this.transitionWaitMs = options.transitionWaitMs ?? 2000
        this.onChange = options.onChange || (() => {})
        this.config = normalizeObsConfig(options.config || DEFAULT_OBS_CONFIG)
        this.client = null
        this._connectGen = 0
        this._listeners = []
        this._transitionWaiters = new Set()
        this.state = {
            status: 'disconnected', // 'disconnected' | 'connecting' | 'connected' | 'error'
            error: '',
            warning: '',
            studioModeEnabled: false,
            programScene: '',
            previewScene: '',
            lastDeck: 'deckA',
            transitioning: false,
        }
    }

    _emit(patch = {}) {
        this.state = { ...this.state, ...patch }
        this.onChange(this.state)
        return this.state
    }

    setConfig(nextConfig) {
        this.config = normalizeObsConfig(nextConfig)
    }

    _sceneForDeck(deckKey) {
        return deckKey === 'deckB' ? this.config.deckBScene : this.config.deckAScene
    }

    _mediaInputForDeck(deckKey) {
        return deckKey === 'deckB' ? this.config.deckBMediaInput : this.config.deckAMediaInput
    }

    hasDeckB() {
        return Boolean(this.config.deckBScene && this.config.deckBScene !== this.config.deckAScene)
    }

    getAlternateDeckKey(deckKey) {
        if (deckKey === 'deckA' && this.hasDeckB()) return 'deckB'
        return 'deckA'
    }

    getNextDeckKey() {
        if (this.config.deckAScene && this.state.previewScene === this.config.deckAScene) {
            return 'deckA'
        }
        if (this.hasDeckB() && this.state.previewScene === this.config.deckBScene) {
            return 'deckB'
        }
        return this.getAlternateDeckKey(this.state.lastDeck)
    }

    isOnStage() {
        return Boolean(this.config.stageScene && this.state.programScene === this.config.stageScene)
    }

    _attachListener(client, eventName, handler) {
        client.on(eventName, handler)
        this._listeners.push({ client, eventName, handler })
    }

    _detachListeners() {
        for (const { client, eventName, handler } of this._listeners) {
            client.off?.(eventName, handler)
        }
        this._listeners = []
        for (const resolve of this._transitionWaiters) {
            resolve()
        }
        this._transitionWaiters.clear()
    }

    _waitForTransitionEnd() {
        if (!this.client) return Promise.resolve()
        return new Promise((resolve) => {
            let done = false
            const finish = () => {
                if (done) return
                done = true
                clearTimeout(timer)
                this._transitionWaiters.delete(finish)
                resolve()
            }
            const timer = setTimeout(finish, this.transitionWaitMs)
            this._transitionWaiters.add(finish)
        })
    }

    async connect(nextConfig = this.config, pageProtocol) {
        const gen = ++this._connectGen
        this.config = normalizeObsConfig(nextConfig)
        const check = validateObsUrl(this.config.url, pageProtocol)
        if (!check.ok) {
            this._emit({ status: 'error', error: check.error, warning: '' })
            return false
        }

        await this.disconnect({ silent: true, preserveGen: true })
        if (gen !== this._connectGen) return false
        this._emit({ status: 'connecting', error: '', warning: check.warning })

        let client = null
        try {
            client = await this.createClient()
            if (gen !== this._connectGen) {
                await client?.disconnect?.().catch(() => {})
                return false
            }
            this.client = client

            this._attachListener(client, 'CurrentProgramSceneChanged', ({ sceneName } = {}) => {
                const patch = { programScene: sceneName || '' }
                if (sceneName === this.config.deckAScene) patch.lastDeck = 'deckA'
                else if (this.hasDeckB() && sceneName === this.config.deckBScene) patch.lastDeck = 'deckB'
                this._emit(patch)
            })
            this._attachListener(client, 'CurrentPreviewSceneChanged', ({ sceneName } = {}) => {
                this._emit({ previewScene: sceneName || '' })
            })
            this._attachListener(client, 'StudioModeStateChanged', ({ studioModeEnabled } = {}) => {
                this._emit({ studioModeEnabled: Boolean(studioModeEnabled) })
            })
            this._attachListener(client, 'SceneTransitionEnded', () => {
                for (const resolve of [...this._transitionWaiters]) {
                    resolve()
                }
            })
            this._attachListener(client, 'MediaInputPlaybackEnded', ({ inputName } = {}) => {
                this._handleMediaEnded(inputName)
            })
            this._attachListener(client, 'ConnectionClosed', () => {
                if (this.client !== client) return
                this._detachListeners()
                this.client = null
                if (this.state.status !== 'disconnected') {
                    this._emit({ status: 'disconnected', transitioning: false })
                }
            })

            await client.connect(this.config.url, this.config.password || undefined)
            if (gen !== this._connectGen) {
                this._detachListeners()
                this.client = null
                await client.disconnect?.().catch(() => {})
                return false
            }

            const [{ studioModeEnabled }, { currentProgramSceneName }] = await Promise.all([
                client.call('GetStudioModeEnabled'),
                client.call('GetCurrentProgramScene'),
            ])
            if (gen !== this._connectGen) {
                this._detachListeners()
                this.client = null
                await client.disconnect?.().catch(() => {})
                return false
            }

            let currentPreviewSceneName = ''
            if (studioModeEnabled) {
                const previewRes = await client.call('GetCurrentPreviewScene')
                if (gen !== this._connectGen) {
                    this._detachListeners()
                    this.client = null
                    await client.disconnect?.().catch(() => {})
                    return false
                }
                currentPreviewSceneName = previewRes?.currentPreviewSceneName || ''
            }

            let lastDeck = this.state.lastDeck
            if (currentProgramSceneName === this.config.deckAScene) lastDeck = 'deckA'
            else if (this.hasDeckB() && currentProgramSceneName === this.config.deckBScene) lastDeck = 'deckB'

            this._emit({
                status: 'connected',
                error: '',
                warning: check.warning,
                studioModeEnabled: Boolean(studioModeEnabled),
                programScene: currentProgramSceneName || '',
                previewScene: currentPreviewSceneName,
                lastDeck,
                transitioning: false,
            })
            return true
        } catch (err) {
            if (gen !== this._connectGen) {
                await client?.disconnect?.().catch(() => {})
                return false
            }
            this._detachListeners()
            this.client = null
            this._emit({
                status: 'error',
                error: err?.message || 'Could not connect to OBS WebSocket.',
                transitioning: false,
            })
            return false
        }
    }

    _handleMediaEnded(inputName) {
        if (!this.config.autoReturnOnMediaEnd || !inputName) return
        if (this.state.status !== 'connected' || this.state.transitioning) return
        const onDeckA = this.state.programScene === this.config.deckAScene && inputName === this.config.deckAMediaInput
        const onDeckB = this.hasDeckB() && this.state.programScene === this.config.deckBScene && inputName === this.config.deckBMediaInput
        if (onDeckA || onDeckB) {
            void this.backToStage()
        }
    }

    async disconnect({ silent = false, preserveGen = false } = {}) {
        if (!preserveGen) this._connectGen++
        const client = this.client
        this._detachListeners()
        this.client = null
        if (client?.disconnect) {
            try {
                await client.disconnect()
            } catch {
                // Ignore disconnect errors
            }
        }
        if (!silent) {
            this._emit({
                status: 'disconnected',
                error: '',
                programScene: '',
                previewScene: '',
                transitioning: false,
            })
        }
    }

    async _restartMediaInputIfConfigured(deckKey) {
        const inputName = this._mediaInputForDeck(deckKey)
        if (!inputName || !this.client) return ''
        try {
            await this.client.call('TriggerMediaInputAction', {
                inputName,
                mediaAction: 'OBS_WEBSOCKET_MEDIA_INPUT_ACTION_RESTART',
            })
            return ''
        } catch (err) {
            return `Media source "${inputName}" did not restart (${err?.message || 'not found'}).`
        }
    }

    async goLive(deckKeyOverride = null) {
        if (this.state.status !== 'connected' || !this.client || this.state.transitioning) {
            return { ok: false }
        }
        const targetDeckKey = deckKeyOverride || this.getNextDeckKey()
        const targetScene = this._sceneForDeck(targetDeckKey)
        if (!targetScene) {
            this._emit({ error: 'Configure a Deck A scene name first.' })
            return { ok: false }
        }
        const alternateDeckKey = this.getAlternateDeckKey(targetDeckKey)
        const alternateScene = this._sceneForDeck(alternateDeckKey)

        this._emit({ transitioning: true, error: '', warning: '' })
        try {
            let warning = ''
            if (this.state.studioModeEnabled) {
                if (this.state.previewScene !== targetScene) {
                    await this.client.call('SetCurrentPreviewScene', { sceneName: targetScene })
                }
                warning = await this._restartMediaInputIfConfigured(targetDeckKey)
                const waitEnd = this._waitForTransitionEnd()
                await this.client.call('TriggerStudioModeTransition')
                await waitEnd
                if (!this.client || this.state.status !== 'connected') {
                    return { ok: false }
                }
                if (this.state.studioModeEnabled && alternateScene) {
                    await this.client.call('SetCurrentPreviewScene', { sceneName: alternateScene })
                }
                this._emit({
                    programScene: targetScene,
                    previewScene: alternateScene || targetScene,
                    lastDeck: targetDeckKey,
                    warning,
                })
            } else {
                warning = await this._restartMediaInputIfConfigured(targetDeckKey)
                await this.client.call('SetCurrentProgramScene', { sceneName: targetScene })
                if (!this.client || this.state.status !== 'connected') {
                    return { ok: false }
                }
                this._emit({
                    programScene: targetScene,
                    lastDeck: targetDeckKey,
                    warning,
                })
            }
            return { ok: true, deckKey: targetDeckKey, sceneName: targetScene }
        } catch (err) {
            this._emit({ error: err?.message || 'Failed to transition OBS scene.' })
            return { ok: false }
        } finally {
            this._emit({ transitioning: false })
        }
    }

    async backToStage() {
        if (this.state.status !== 'connected' || !this.client || this.state.transitioning) {
            return { ok: false }
        }
        const stageScene = this.config.stageScene
        if (!stageScene) {
            this._emit({ error: 'Configure a Stage scene name first.' })
            return { ok: false }
        }
        if (this.state.programScene === stageScene) {
            return { ok: true, noop: true }
        }

        // Preserve an already-cued alternate deck in Preview; otherwise stage the next deck.
        let upcomingDeckKey = this.getNextDeckKey()
        if (this.state.programScene === this.config.deckAScene) {
            upcomingDeckKey = this.getAlternateDeckKey('deckA')
        } else if (this.hasDeckB() && this.state.programScene === this.config.deckBScene) {
            upcomingDeckKey = this.getAlternateDeckKey('deckB')
        }
        const upcomingDeckScene = this._sceneForDeck(upcomingDeckKey)

        this._emit({ transitioning: true, error: '', warning: '' })
        try {
            if (this.state.studioModeEnabled) {
                if (this.state.previewScene !== stageScene) {
                    await this.client.call('SetCurrentPreviewScene', { sceneName: stageScene })
                }
                const waitEnd = this._waitForTransitionEnd()
                await this.client.call('TriggerStudioModeTransition')
                await waitEnd
                if (!this.client || this.state.status !== 'connected') {
                    return { ok: false }
                }
                if (this.state.studioModeEnabled && upcomingDeckScene) {
                    await this.client.call('SetCurrentPreviewScene', { sceneName: upcomingDeckScene })
                }
                this._emit({
                    programScene: stageScene,
                    previewScene: upcomingDeckScene || stageScene,
                })
            } else {
                await this.client.call('SetCurrentProgramScene', { sceneName: stageScene })
                if (!this.client || this.state.status !== 'connected') {
                    return { ok: false }
                }
                this._emit({ programScene: stageScene })
            }
            return { ok: true, sceneName: stageScene }
        } catch (err) {
            this._emit({ error: err?.message || 'Failed to return to Stage scene.' })
            return { ok: false }
        } finally {
            this._emit({ transitioning: false })
        }
    }

    async cueDeck(deckKey) {
        if (this.state.status !== 'connected' || !this.client || !this.state.studioModeEnabled || this.state.transitioning) {
            return false
        }
        const sceneName = this._sceneForDeck(deckKey)
        if (!sceneName) return false
        try {
            await this.client.call('SetCurrentPreviewScene', { sceneName })
            this._emit({ previewScene: sceneName, error: '' })
            return true
        } catch (err) {
            this._emit({ error: err?.message || `Failed to cue ${sceneName}.` })
            return false
        }
    }
}
