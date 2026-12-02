import assert from 'node:assert/strict'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { h, render } from 'preact'
import { act } from 'preact/test-utils'
import { createServer } from 'vite'

class TestNode {
    constructor(localName, data = '') {
        this.localName = localName
        this.data = data
        this.nodeType = localName ? 1 : 3
        this.parentNode = null
        this.childNodes = []
        this.attributes = {}
        this.listeners = {}
        this.style = { setProperty() {} }
        this.value = ''
    }

    get firstChild() { return this.childNodes[0] ?? null }
    get nextSibling() {
        return this.parentNode?.childNodes[this.parentNode.childNodes.indexOf(this) + 1] ?? null
    }
    get textContent() {
        return this.nodeType === 3 ? this.data : this.childNodes.map(node => node.textContent).join('')
    }

    setAttribute(name, value) { this.attributes[name] = value }
    removeAttribute(name) { delete this.attributes[name] }
    addEventListener(type, listener) { this.listeners[type] = listener }
    removeEventListener(type) { delete this.listeners[type] }
    focus() { document.activeElement = this }
    querySelector() { return null }
    querySelectorAll() { return [] }

    appendChild(node) { this.insertBefore(node, null) }
    insertBefore(node, next) {
        if (node === next) return
        node.parentNode?.removeChild(node)
        const index = next ? this.childNodes.indexOf(next) : this.childNodes.length
        this.childNodes.splice(index, 0, node)
        node.parentNode = this
    }
    removeChild(node) {
        this.childNodes.splice(this.childNodes.indexOf(node), 1)
        node.parentNode = null
    }

    find(predicate) {
        if (predicate(this)) return this
        for (const node of this.childNodes) {
            const result = node.find(predicate)
            if (result) return result
        }
        return null
    }

    findAll(predicate, acc = []) {
        if (predicate(this)) acc.push(this)
        for (const node of this.childNodes) {
            node.findAll(predicate, acc)
        }
        return acc
    }

    dispatch(type, extra = {}) {
        const cap = type.charAt(0).toUpperCase() + type.slice(1)
        const resolvedType = this.listeners[type] ? type : cap
        const listener = this.listeners[resolvedType]
        assert.ok(listener, `Expected ${type} listener on <${this.localName}>`)
        return listener.call(this, {
            type: resolvedType,
            target: this,
            currentTarget: this,
            preventDefault() {},
            stopPropagation() {},
            ...extra,
        })
    }
}

async function createVite() {
    return createServer({
        root: fileURLToPath(new URL('../../../../', import.meta.url)),
        optimizeDeps: { noDiscovery: true, include: [] },
        server: { middlewareMode: true, ws: false, watch: null },
    })
}

test('ShowSettingsModal edits venue_name, name, join_code, songbook_id, and clears venue_name', async () => {
    const vite = await createVite()
    const beforeDocument = globalThis.document
    globalThis.document = {
        createElementNS: (_, name) => new TestNode(name),
        createTextNode: data => new TestNode(null, data),
        activeElement: null,
    }

    try {
        const { ShowSettingsModal } = await vite.ssrLoadModule('/src/pages/kj/components/ShowSettingsModal.jsx')
        const savedPayloads = []
        const root = new TestNode('div')

        const baseEvent = {
            id: 'evt-1',
            name: 'Tuesday Live',
            venue_name: "O'Malley's",
            join_code: 'OMALLEY',
            songbook_id: 'sb-1',
            rotation_mode: 'round_robin',
            allow_key_change: true,
            allow_write_ins: false,
            allow_song_replacement: true,
            recurring: false,
        }
        const songbooks = [
            { id: 'sb-1', name: 'Main Book', song_count: 100, static_ready: true, permissions: { can_host_shows: true } },
            { id: 'sb-2', name: 'Backup Book', song_count: 25, static_ready: true, permissions: { can_host_shows: true } },
        ]

        act(() => {
            render(
                h(ShowSettingsModal, {
                    isOpen: true,
                    onClose: () => {},
                    currentEvent: baseEvent,
                    songbooks,
                    onSaveSettings: async (payload) => {
                        savedPayloads.push(payload)
                        return true
                    },
                }),
                root
            )
        })

        const venueInput = root.find(n => n.localName === 'input' && n.attributes.name === 'venue_name')
        const nameInput = root.find(n => n.localName === 'input' && n.attributes.name === 'name')
        const codeInput = root.find(n => n.localName === 'input' && n.attributes.name === 'join_code')
        const bookSelect = root.find(n => n.localName === 'select' && n.attributes.name === 'songbook_id')
        const form = root.find(n => n.localName === 'form')

        assert.equal(venueInput.value, "O'Malley's")
        assert.equal(nameInput.value, 'Tuesday Live')
        assert.equal(codeInput.value, 'OMALLEY')
        assert.equal(bookSelect.value, 'sb-1')

        // Submitting without changing join_code or songbook_id omits them from PATCH payload
        await act(async () => {
            await form.dispatch('submit')
        })
        assert.equal(savedPayloads.length, 1)
        assert.equal(savedPayloads[0].name, 'Tuesday Live')
        assert.equal(savedPayloads[0].venue_name, "O'Malley's")
        assert.equal('join_code' in savedPayloads[0], false)
        assert.equal('songbook_id' in savedPayloads[0], false)

        // Edit all details
        act(() => {
            venueInput.value = '  The Dubliner  '
            venueInput.dispatch('input')
            nameInput.value = '  Friday Remix  '
            nameInput.dispatch('input')
            codeInput.value = 'dub-22!'
            codeInput.dispatch('input')
            bookSelect.value = 'sb-2'
            bookSelect.dispatch('change')
        })

        // Re-render with updated reference for the same event id (like a background poll)
        // and verify unsaved edits are preserved!
        act(() => {
            render(
                h(ShowSettingsModal, {
                    isOpen: true,
                    onClose: () => {},
                    currentEvent: { ...baseEvent, current_round: 2 },
                    songbooks,
                    onSaveSettings: async (payload) => {
                        savedPayloads.push(payload)
                        return true
                    },
                }),
                root
            )
        })
        assert.equal(venueInput.value, '  The Dubliner  ')
        assert.equal(nameInput.value, '  Friday Remix  ')
        assert.equal(codeInput.value, 'DUB22')
        assert.equal(bookSelect.value, 'sb-2')

        await act(async () => {
            await form.dispatch('submit')
        })
        assert.equal(savedPayloads.length, 2)
        assert.deepEqual(
            {
                name: savedPayloads[1].name,
                venue_name: savedPayloads[1].venue_name,
                join_code: savedPayloads[1].join_code,
                songbook_id: savedPayloads[1].songbook_id,
            },
            {
                name: 'Friday Remix',
                venue_name: 'The Dubliner',
                join_code: 'DUB22',
                songbook_id: 'sb-2',
            }
        )

        // Clear venue_name -> explicitly sends ""
        act(() => {
            venueInput.value = '   '
            venueInput.dispatch('input')
        })
        await act(async () => {
            await form.dispatch('submit')
        })
        assert.equal(savedPayloads.length, 3)
        assert.equal(savedPayloads[2].venue_name, '')
    } finally {
        globalThis.document = beforeDocument
        await vite.close()
    }
})

test('ShowSettingsModal preserves detached or non-hostable current songbook options and validates name and join_code', async () => {
    const vite = await createVite()
    const beforeDocument = globalThis.document
    globalThis.document = {
        createElementNS: (_, name) => new TestNode(name),
        createTextNode: data => new TestNode(null, data),
        activeElement: null,
    }

    try {
        const { ShowSettingsModal } = await vite.ssrLoadModule('/src/pages/kj/components/ShowSettingsModal.jsx')
        const savedPayloads = []
        const root = new TestNode('div')

        // 1. Revoked grant show: currentEvent.songbook_id is not in hostableSongbooks
        act(() => {
            render(
                h(ShowSettingsModal, {
                    isOpen: true,
                    onClose: () => {},
                    currentEvent: {
                        id: 'evt-revoked',
                        name: 'Collab Show',
                        venue_name: 'Club',
                        join_code: 'COLLAB',
                        songbook_id: 'sb-revoked',
                        rotation_mode: 'round_robin',
                    },
                    songbooks: [
                        { id: 'sb-revoked', name: 'Revoked Book', song_count: 10, permissions: { can_host_shows: false } },
                        { id: 'sb-owned', name: 'Owned Book', song_count: 20, static_ready: true, permissions: { can_host_shows: true } },
                    ],
                    onSaveSettings: async (payload) => {
                        savedPayloads.push(payload)
                        return true
                    },
                }),
                root
            )
        })

        const bookSelect = root.find(n => n.localName === 'select' && n.attributes.name === 'songbook_id')
        const optionValues = bookSelect.findAll(n => n.localName === 'option').map(o => o.value ?? o.attributes.value)
        assert.deepEqual(optionValues, ['sb-revoked', 'sb-owned'])
        assert.equal(bookSelect.value, 'sb-revoked')

        const nameInput = root.find(n => n.localName === 'input' && n.attributes.name === 'name')
        const codeInput = root.find(n => n.localName === 'input' && n.attributes.name === 'join_code')
        const form = root.find(n => n.localName === 'form')
        assert.ok(form.attributes.noValidate !== undefined || form.attributes.novalidate !== undefined, 'expected noValidate on settings form')

        // Initially aria-invalid is false and no error message is linked
        assert.equal(nameInput.attributes['aria-invalid'], 'false')
        assert.equal(codeInput.attributes['aria-invalid'], 'false')

        // Blur validation triggers on empty edited title
        act(() => {
            nameInput.value = '   '
            nameInput.dispatch('input')
        })
        act(() => {
            nameInput.dispatch('blur')
        })
        assert.equal(nameInput.attributes['aria-invalid'], 'true')
        assert.match(root.textContent, /Please enter a show title/)

        // Blank name blocks submit, focuses title input, sets aria-invalid & aria-describedby
        await act(async () => {
            await form.dispatch('submit')
        })
        assert.equal(savedPayloads.length, 0)
        assert.equal(nameInput.attributes['aria-invalid'], 'true')
        assert.ok(nameInput.attributes['aria-describedby'])
        assert.equal(globalThis.document.activeElement, nameInput)

        // Typing a valid title clears name error
        act(() => {
            nameInput.value = 'Valid Title'
            nameInput.dispatch('input')
        })
        assert.equal(nameInput.attributes['aria-invalid'], 'false')

        // Random Code button populates a valid join code
        const randomCodeBtn = root.find(n => n.localName === 'button' && n.textContent.includes('Random Code'))
        assert.ok(randomCodeBtn, 'expected Random Code button')
        act(() => {
            randomCodeBtn.dispatch('click')
        })
        assert.match(codeInput.value, /^[A-Z0-9]{6}$/)

        // Blank join_code when event has join_code blocks submit and focuses code input
        act(() => {
            codeInput.value = ''
            codeInput.dispatch('input')
        })
        await act(async () => {
            await form.dispatch('submit')
        })
        assert.equal(savedPayloads.length, 0)
        assert.equal(codeInput.attributes['aria-invalid'], 'true')
        assert.equal(globalThis.document.activeElement, codeInput)
        assert.match(root.textContent, /Please enter a 1–16 character join code/)

        // Fix join_code and simulate server rejecting (onSaveSettings returns false) -> modal stays open & preserves value
        act(() => {
            codeInput.value = 'TAKEN9'
            codeInput.dispatch('input')
        })
        const failingRoot = new TestNode('div')
        let closedOnFailure = false
        act(() => {
            render(
                h(ShowSettingsModal, {
                    isOpen: true,
                    onClose: () => { closedOnFailure = true },
                    currentEvent: { id: 'evt-fail', name: 'Live', join_code: 'LIVE1', rotation_mode: 'fcfs' },
                    onSaveSettings: async () => false,
                }),
                failingRoot
            )
        })
        const failNameInput = failingRoot.find(n => n.localName === 'input' && n.attributes.name === 'name')
        act(() => {
            failNameInput.value = 'Unsaved Edit'
            failNameInput.dispatch('input')
        })
        await act(async () => {
            await failingRoot.find(n => n.localName === 'form').dispatch('submit')
        })
        assert.equal(closedOnFailure, false)
        assert.equal(failNameInput.value, 'Unsaved Edit')

        // 2. Detached ended show omits songbook_id when unchanged
        const detachedRoot = new TestNode('div')
        act(() => {
            render(
                h(ShowSettingsModal, {
                    isOpen: true,
                    onClose: () => {},
                    currentEvent: {
                        id: 'evt-detached',
                        name: 'Detached Show',
                        venue_name: '',
                        join_code: 'DETACH',
                        songbook_id: '',
                        detached_songbook_name: 'Old Book',
                        status: 'ended',
                        rotation_mode: 'fcfs',
                    },
                    songbooks: [
                        { id: 'sb-owned', name: 'Owned Book', song_count: 20, static_ready: true, permissions: { can_host_shows: true } },
                    ],
                    onSaveSettings: async (payload) => {
                        savedPayloads.push(payload)
                        return true
                    },
                }),
                detachedRoot
            )
        })
        const detachedSelect = detachedRoot.find(n => n.localName === 'select' && n.attributes.name === 'songbook_id')
        assert.equal(detachedSelect.value, '')
        assert.match(detachedSelect.textContent, /Detached \(Old Book removed\)/)
        const detachedForm = detachedRoot.find(n => n.localName === 'form')
        await act(async () => {
            await detachedForm.dispatch('submit')
        })
        assert.equal(savedPayloads.length, 1)
        assert.equal('songbook_id' in savedPayloads[0], false)
    } finally {
        globalThis.document = beforeDocument
        await vite.close()
    }
})

test('publicBookHelpers detects and merges updated event_name, venue_name, join_code, and songbook_id', async () => {
    const vite = await createVite()
    try {
        const { hasEventMetadataUpdate, mergeEventQueueUpdate } = await vite.ssrLoadModule('/src/pages/singer/publicBookHelpers.js')

        assert.equal(hasEventMetadataUpdate({ event_name: 'New Show' }), true)
        assert.equal(hasEventMetadataUpdate({ venue_name: '' }), true)
        assert.equal(hasEventMetadataUpdate({ join_code: 'NEWCODE' }), true)
        assert.equal(hasEventMetadataUpdate({ songbook_id: 'sb-2' }), true)

        const merged = mergeEventQueueUpdate(
            { id: 'ev-1', name: 'Old', venue_name: 'Old Pub', join_code: 'OLD', songbook_id: 'sb-1', public_songbook_id: 'pub-1', status: 'active' },
            { event_name: 'New Show', venue_name: '', join_code: 'NEW1', songbook_id: 'sb-2' }
        )
        assert.equal(merged.name, 'New Show')
        assert.equal(merged.venue_name, '')
        assert.equal(merged.join_code, 'NEW1')
        assert.equal(merged.songbook_id, 'sb-2')
        assert.equal(merged.public_songbook_id, '')
    } finally {
        await vite.close()
    }
})
