import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import { ObsStudioController, validateObsUrl } from './obsController.js'

function createMockObsClient({
    studioModeEnabled = true,
    programScene = 'Stage',
    previewScene = 'Deck A',
    swapOnTransition = true,
    failMediaRestart = false,
} = {}) {
    const calls = []
    const listeners = new Map()
    let currentProgram = programScene
    let currentPreview = previewScene

    const emit = (eventName, payload) => {
        for (const fn of listeners.get(eventName) || []) {
            fn(payload)
        }
    }

    const client = {
        calls,
        emit,
        on(eventName, fn) {
            if (!listeners.has(eventName)) listeners.set(eventName, new Set())
            listeners.get(eventName).add(fn)
        },
        off(eventName, fn) {
            listeners.get(eventName)?.delete(fn)
        },
        async connect(url, password) {
            calls.push(['connect', { url, password }])
        },
        async disconnect() {
            calls.push(['disconnect', {}])
        },
        async call(method, params = {}) {
            calls.push([method, params])
            switch (method) {
            case 'GetStudioModeEnabled':
                return { studioModeEnabled }
            case 'GetCurrentProgramScene':
                return { currentProgramSceneName: currentProgram }
            case 'GetCurrentPreviewScene':
                return { currentPreviewSceneName: currentPreview }
            case 'SetCurrentPreviewScene':
                currentPreview = params.sceneName
                return {}
            case 'SetCurrentProgramScene':
                currentProgram = params.sceneName
                return {}
            case 'TriggerMediaInputAction':
                if (failMediaRestart) throw new Error('Input not found')
                return {}
            case 'TriggerStudioModeTransition': {
                const prevProgram = currentProgram
                currentProgram = currentPreview
                if (swapOnTransition) {
                    currentPreview = prevProgram
                }
                setTimeout(() => emit('SceneTransitionEnded', { transitionName: 'Fade' }), 5)
                return {}
            }
            default:
                return {}
            }
        },
    }
    return client
}

describe('ObsStudioController', () => {
    it('executes 3-scene Studio Mode cycle (Stage -> Deck A -> Stage -> Deck B) waiting for transition end', async () => {
        const mock = createMockObsClient({
            studioModeEnabled: true,
            programScene: 'Stage',
            previewScene: 'Deck A',
            swapOnTransition: true,
        })
        const ctrl = new ObsStudioController({
            createClient: async () => mock,
            transitionWaitMs: 200,
        })

        const connected = await ctrl.connect({
            url: 'ws://127.0.0.1:4455',
            stageScene: 'Stage',
            deckAScene: 'Deck A',
            deckBScene: 'Deck B',
            deckAMediaInput: 'Player A',
            deckBMediaInput: '',
        })
        assert.equal(connected, true)
        assert.equal(ctrl.isOnStage(), true)
        assert.equal(ctrl.getNextDeckKey(), 'deckA')

        // 1. Go Live -> Deck A, restarts Player A, waits for SceneTransitionEnded, then stages Deck B
        const goA = await ctrl.goLive()
        assert.equal(goA.ok, true)
        assert.equal(goA.sceneName, 'Deck A')
        assert.equal(ctrl.state.programScene, 'Deck A')
        assert.equal(ctrl.state.previewScene, 'Deck B')
        assert.ok(
            mock.calls.some(([m, p]) => m === 'TriggerMediaInputAction' && p.inputName === 'Player A' && p.mediaAction === 'OBS_WEBSOCKET_MEDIA_INPUT_ACTION_RESTART')
        )
        const lastPreviewSetAfterGoA = [...mock.calls].reverse().find(([m]) => m === 'SetCurrentPreviewScene')
        assert.equal(lastPreviewSetAfterGoA[1].sceneName, 'Deck B')

        // 2. Back to Stage -> fades to Stage and restores Deck B in Preview
        const back1 = await ctrl.backToStage()
        assert.equal(back1.ok, true)
        assert.equal(ctrl.state.programScene, 'Stage')
        assert.equal(ctrl.state.previewScene, 'Deck B')
        assert.equal(ctrl.getNextDeckKey(), 'deckB')

        // 3. Go Live -> Deck B (no media input configured -> no TriggerMediaInputAction), stages Deck A
        const callsBeforeGoB = mock.calls.length
        const goB = await ctrl.goLive()
        assert.equal(goB.ok, true)
        assert.equal(goB.sceneName, 'Deck B')
        assert.equal(ctrl.state.programScene, 'Deck B')
        assert.equal(ctrl.state.previewScene, 'Deck A')
        const goBCalls = mock.calls.slice(callsBeforeGoB)
        assert.equal(goBCalls.some(([m]) => m === 'TriggerMediaInputAction'), false)
    })

    it('handles non-fatal media restart failure and Studio Mode OFF fallback', async () => {
        const mock = createMockObsClient({
            studioModeEnabled: false,
            programScene: 'Stage',
            failMediaRestart: true,
        })
        const ctrl = new ObsStudioController({
            createClient: async () => mock,
        })
        await ctrl.connect({
            url: 'ws://127.0.0.1:4455',
            stageScene: 'Stage',
            deckAScene: 'Deck A',
            deckBScene: '',
            deckAMediaInput: 'Missing Input',
        })

        const goA = await ctrl.goLive()
        assert.equal(goA.ok, true)
        assert.equal(ctrl.state.programScene, 'Deck A')
        assert.match(ctrl.state.warning, /Missing Input/)
        assert.ok(mock.calls.some(([m, p]) => m === 'SetCurrentProgramScene' && p.sceneName === 'Deck A'))

        const back = await ctrl.backToStage()
        assert.equal(back.ok, true)
        assert.equal(ctrl.state.programScene, 'Stage')
    })

    it('honors opt-in autoReturnOnMediaEnd only when enabled and matching live deck input', async () => {
        const mock = createMockObsClient({
            studioModeEnabled: false,
            programScene: 'Deck A',
        })
        const ctrl = new ObsStudioController({
            createClient: async () => mock,
        })
        await ctrl.connect({
            url: 'ws://127.0.0.1:4455',
            stageScene: 'Stage',
            deckAScene: 'Deck A',
            deckBScene: 'Deck B',
            deckAMediaInput: 'VLC A',
            autoReturnOnMediaEnd: false,
        })

        // Disabled by default -> ignores MediaInputPlaybackEnded
        mock.emit('MediaInputPlaybackEnded', { inputName: 'VLC A' })
        await new Promise(r => setTimeout(r, 10))
        assert.equal(ctrl.state.programScene, 'Deck A')

        // Enabled -> transitions back to Stage when matching live deck input ends
        ctrl.setConfig({ ...ctrl.config, autoReturnOnMediaEnd: true })
        mock.emit('MediaInputPlaybackEnded', { inputName: 'VLC A' })
        await new Promise(r => setTimeout(r, 20))
        assert.equal(ctrl.state.programScene, 'Stage')
    })

    it('validates WebSocket URLs and warns on insecure non-localhost ws:// from HTTPS', () => {
        assert.equal(validateObsUrl('', 'https:').ok, false)
        assert.equal(validateObsUrl('http://127.0.0.1:4455', 'https:').ok, false)

        const local = validateObsUrl('ws://127.0.0.1:4455', 'https:')
        assert.equal(local.ok, true)
        assert.equal(local.warning, '')

        const lan = validateObsUrl('ws://192.168.1.50:4455', 'https:')
        assert.equal(lan.ok, true)
        assert.match(lan.warning, /HTTPS/)
    })

    it('cancels stale in-flight connect() when disconnect() runs and handles ConnectionClosed mid-transition', async () => {
        let resolveConnect
        const firstClient = createMockObsClient({ studioModeEnabled: true, programScene: 'Stage', previewScene: 'Deck A' })
        firstClient.connect = () => new Promise((r) => { resolveConnect = r })

        const ctrl = new ObsStudioController({
            createClient: async () => firstClient,
            transitionWaitMs: 200,
        })

        const pendingConnect = ctrl.connect({ url: 'ws://127.0.0.1:4455', stageScene: 'Stage', deckAScene: 'Deck A' })
        await ctrl.disconnect()
        resolveConnect?.()
        assert.equal(await pendingConnect, false)
        assert.equal(ctrl.state.status, 'disconnected')
        assert.equal(ctrl.client, null)

        // Now connect cleanly and emit ConnectionClosed mid-transition
        const liveClient = createMockObsClient({ studioModeEnabled: true, programScene: 'Stage', previewScene: 'Deck A' })
        liveClient.call = async (method, params) => {
            if (method === 'TriggerStudioModeTransition') {
                setTimeout(() => liveClient.emit('ConnectionClosed'), 5)
                return {}
            }
            return createMockObsClient({ studioModeEnabled: true, programScene: 'Stage', previewScene: 'Deck A' }).call(method, params)
        }
        const ctrl2 = new ObsStudioController({
            createClient: async () => liveClient,
            transitionWaitMs: 200,
        })
        await ctrl2.connect({ url: 'ws://127.0.0.1:4455', stageScene: 'Stage', deckAScene: 'Deck A', deckBScene: 'Deck B' })
        assert.equal(await ctrl2.cueDeck('deckB'), true)
        assert.equal(ctrl2.state.previewScene, 'Deck B')

        const res = await ctrl2.goLive()
        assert.equal(res.ok, false)
        assert.equal(ctrl2.state.status, 'disconnected')
        assert.equal(ctrl2.state.transitioning, false)
    })
})
