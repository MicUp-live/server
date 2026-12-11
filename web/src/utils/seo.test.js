import test from 'node:test'
import assert from 'node:assert/strict'
import { applyRouteSeo, normalizePath, routeSeo } from './seo.js'

test('home and /why are the only indexable routes', () => {
    assert.deepEqual(routeSeo('/'), {
        title: 'MicUp.live — Karaoke song requests and live queue',
        indexable: true,
        canonical: 'https://micup.live/',
    })
    const why = routeSeo('/why/?utm=1#top')
    assert.equal(why.indexable, true)
    assert.equal(why.canonical, 'https://micup.live/why')
    assert.match(why.title, /^Why MicUp\.live\?/)
})

test('private and ephemeral routes are noindex without a canonical', () => {
    const paths = [
        '/login', '/verify-email', '/reset-password', '/invitations/accept', '/kj/songbooks', '/kj/queue/123',
        '/stage/event/1', '/stage/abc', '/kiosk/abc', '/favorites', '/e/ABC123', '/event/evt_1', '/book/my-book', '/docs', '/docs/faq',
    ]
    for (const path of paths) {
        const seo = routeSeo(path)
        assert.equal(seo.indexable, false, path)
        assert.equal(seo.canonical, '', path)
    }
})

test('unknown routes are noindex with a not-found title', () => {
    const seo = routeSeo('/definitely/not/a/route')
    assert.equal(seo.indexable, false)
    assert.equal(seo.title, 'Page not found — MicUp.live')
    assert.equal(routeSeo('/e').title, 'MicUp.live')
    assert.equal(routeSeo('/events').title, 'Page not found — MicUp.live')
})

test('normalizePath strips query, hash, and trailing slashes', () => {
    assert.equal(normalizePath('/why/'), '/why')
    assert.equal(normalizePath('/e/ABC?x=1'), '/e/ABC')
    assert.equal(normalizePath(''), '/')
    assert.equal(normalizePath('/#x'), '/')
})

function fakeDocument() {
    const children = []
    const make = (tag) => {
        const attrs = {}
        const el = {
            tag,
            attrs,
            setAttribute: (key, value) => { attrs[key] = value },
            remove: () => { children.splice(children.indexOf(el), 1) },
        }
        return el
    }
    const matches = (el, selector) => {
        const meta = /^meta\[name="(.+)"\]$/.exec(selector)
        if (meta) return el.tag === 'meta' && el.attrs.name === meta[1]
        const link = /^link\[rel="(.+)"\]$/.exec(selector)
        return Boolean(link) && el.tag === 'link' && el.attrs.rel === link[1]
    }
    return {
        title: '',
        children,
        createElement: make,
        head: {
            appendChild: (el) => { children.push(el) },
            querySelector: (selector) => children.find((el) => matches(el, selector)) || null,
        },
    }
}

test('applyRouteSeo toggles robots and canonical without duplicating elements', () => {
    const doc = fakeDocument()
    applyRouteSeo(doc, routeSeo('/why'))
    assert.equal(doc.title.startsWith('Why MicUp.live?'), true)
    assert.deepEqual(doc.children.map((el) => el.attrs), [{ rel: 'canonical', href: 'https://micup.live/why' }])

    applyRouteSeo(doc, routeSeo('/e/ABC123'))
    assert.deepEqual(doc.children.map((el) => el.attrs), [{ name: 'robots', content: 'noindex, nofollow' }])

    applyRouteSeo(doc, routeSeo('/login'))
    assert.equal(doc.children.length, 1)
    assert.equal(doc.title, 'Sign in — MicUp.live')

    applyRouteSeo(doc, routeSeo('/'))
    assert.deepEqual(doc.children.map((el) => el.attrs), [{ rel: 'canonical', href: 'https://micup.live/' }])
    assert.equal(doc.title, 'MicUp.live — Karaoke song requests and live queue')
})
