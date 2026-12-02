import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import { copyText } from './clipboard.js'

describe('copyText clipboard helper', () => {
    it('uses navigator.clipboard.writeText when available', async () => {
        const beforeNav = globalThis.navigator
        let copied = ''
        Object.defineProperty(globalThis, 'navigator', {
            configurable: true,
            value: {
                clipboard: {
                    writeText: async (text) => {
                        copied = text
                    },
                },
            },
        })
        try {
            const ok = await copyText('Queen - Bohemian Rhapsody')
            assert.equal(ok, true)
            assert.equal(copied, 'Queen - Bohemian Rhapsody')
        } finally {
            Object.defineProperty(globalThis, 'navigator', { configurable: true, value: beforeNav })
        }
    })

    it('falls back to readonly textarea + execCommand(copy) and restores focus when Clipboard API rejects', async () => {
        const beforeNav = globalThis.navigator
        const beforeDoc = globalThis.document
        let restoredFocusOpts = null
        const triggerButton = {
            focus(opts) {
                restoredFocusOpts = opts
            },
        }
        let appendedField = null
        let execCalled = false

        Object.defineProperty(globalThis, 'navigator', {
            configurable: true,
            value: {
                clipboard: {
                    writeText: async () => {
                        throw new Error('NotAllowedError in OBS CEF')
                    },
                },
            },
        })
        globalThis.document = {
            activeElement: triggerButton,
            createElement: (tag) => ({
                tagName: tag,
                attributes: {},
                style: {},
                value: '',
                setAttribute(k, v) { this.attributes[k] = v },
                focus() {},
                select() {},
                setSelectionRange() {},
                remove() { this.removed = true },
            }),
            body: {
                appendChild(el) {
                    appendedField = el
                },
            },
            execCommand(cmd) {
                execCalled = cmd === 'copy'
                return true
            },
        }

        try {
            const ok = await copyText('Journey - Don\'t Stop Believin\'')
            assert.equal(ok, true)
            assert.equal(execCalled, true)
            assert.equal(appendedField.attributes.readonly, '')
            assert.equal(appendedField.removed, true)
            assert.deepEqual(restoredFocusOpts, { preventScroll: true })
        } finally {
            Object.defineProperty(globalThis, 'navigator', { configurable: true, value: beforeNav })
            globalThis.document = beforeDoc
        }
    })

    it('returns false when text is empty or all copy paths fail', async () => {
        assert.equal(await copyText(''), false)
        const beforeNav = globalThis.navigator
        const beforeDoc = globalThis.document
        Object.defineProperty(globalThis, 'navigator', { configurable: true, value: undefined })
        globalThis.document = undefined
        try {
            assert.equal(await copyText('Song'), false)
        } finally {
            Object.defineProperty(globalThis, 'navigator', { configurable: true, value: beforeNav })
            globalThis.document = beforeDoc
        }
    })
})
