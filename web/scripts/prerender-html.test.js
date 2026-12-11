import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import { applyPageHead, injectBody } from './prerender-html.js'
import { PRERENDERED_PAGE_META } from '../src/utils/seo.js'

const template = fs.readFileSync(fileURLToPath(new URL('../index.html', import.meta.url)), 'utf8')
const count = (html, needle) => html.split(needle).length - 1

test('/why head metadata replaces the shell tags without duplicating any', () => {
    const meta = PRERENDERED_PAGE_META['/why']
    const html = applyPageHead(template, { ...meta, url: 'https://micup.live/why' })
    assert.equal(count(html, '<title>'), 1)
    assert.equal(count(html, 'rel="canonical"'), 1)
    assert.equal(count(html, 'name="description"'), 1)
    assert.equal(count(html, 'property="og:title"'), 1)
    assert.equal(count(html, 'property="og:url"'), 1)
    assert.equal(count(html, 'name="twitter:title"'), 1)
    assert.ok(html.includes(`<title>${meta.title}</title>`))
    assert.ok(html.includes('<link rel="canonical" href="https://micup.live/why" />'))
    assert.ok(html.includes('<meta property="og:url" content="https://micup.live/why" />'))
    assert.ok(html.includes(`<meta property="og:title" content="${meta.title}" />`))
    assert.ok(html.includes(`<meta name="twitter:description" content="${meta.ogDescription}" />`))
    // Shared tags survive.
    assert.ok(html.includes('og:image" content="https://micup.live/og-image.png"'))
    assert.ok(html.includes('application/ld+json'))
    assert.ok(!html.includes('https://micup.live/" />\n    <meta property="og:type"'))
})

test('head values are HTML-escaped', () => {
    const html = applyPageHead(template, {
        title: 'A & "B" <c>',
        description: 'x "y"',
        ogDescription: 'z',
        url: 'https://micup.live/why',
    })
    assert.ok(html.includes('<title>A &amp; &quot;B&quot; &lt;c&gt;</title>'))
    assert.ok(html.includes('content="x &quot;y&quot;"'))
})

test('injectBody fills the mount point and marks it prerendered', () => {
    const html = injectBody(template, '<main>hi</main>')
    assert.ok(html.includes('<div id="app" data-prerendered><main>hi</main></div>'))
    assert.ok(!html.includes('<div id="app"></div>'))
})

test('injectBody and applyPageHead fail loudly when the template drifts', () => {
    assert.throws(() => injectBody('<html></html>', 'x'), /mount point/)
    assert.throws(() => applyPageHead('<title>x</title>', PRERENDERED_PAGE_META['/why']), /not found/)
})
