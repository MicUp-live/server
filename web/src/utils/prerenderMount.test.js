import test from 'node:test'
import assert from 'node:assert/strict'
import { mountApp } from './prerenderMount.js'

function fakeRoot({ prerendered }) {
    const attrs = new Set(prerendered ? ['data-prerendered'] : [])
    const root = {
        id: 'app',
        removed: false,
        sibling: null,
        hasAttribute: (name) => attrs.has(name),
        after(node) { root.sibling = node },
        remove() { root.removed = true },
    }
    return root
}
const doc = { createElement: () => ({ hidden: false, className: '', id: '' }) }

test('a plain shell renders straight into #app', () => {
    const root = fakeRoot({ prerendered: false })
    let target
    const mounted = mountApp(doc, root, (container, onReady) => {
        target = container
        assert.equal(onReady, null)
    })
    assert.equal(target, root)
    assert.equal(mounted, root)
    assert.equal(root.removed, false)
    assert.equal(root.sibling, null)
})

test('a prerendered page stays until the live app is ready, then #app is replaced exactly once', () => {
    const root = fakeRoot({ prerendered: true })
    let target
    let ready
    const live = mountApp(doc, root, (container, onReady) => {
        target = container
        ready = onReady
    })
    assert.notEqual(target, root, 'live app must never render into the prerendered DOM')
    assert.equal(root.sibling, live)
    assert.equal(live.hidden, true)
    assert.equal(root.removed, false)

    ready()
    ready()
    assert.equal(root.removed, true)
    assert.equal(live.hidden, false)
    assert.equal(live.id, 'app')
    assert.equal(live.className, 'app-prerender-swap')
})
