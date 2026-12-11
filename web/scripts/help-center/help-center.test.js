import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { findMissingScreenshots, generateHelpCenter, referencedScreenshots } from './build.js'
import { readManifestEntries } from './manifest.js'
import { helpCenterPlugin } from './plugin.js'
import { REFERENCE_PAGES } from './reference-pages.js'
import { localTargets, validateHelpCenter } from './validate.js'

const HERE = path.dirname(fileURLToPath(import.meta.url))
const PUBLIC_DIR = path.resolve(HERE, '../../public')
const HELP_DIR = path.join(PUBLIC_DIR, 'docs/help')
const ORIGIN = 'https://micup.live'

const REFERENCE_SLUGS = [
    'quickstart',
    'kj-guide',
    'catalogs',
    'collaboration',
    'openkj',
    'virtualdj',
    'developer-api',
    'stage-kiosk',
    'singers',
    'faq',
]
const WALKTHROUGH_SLUGS = [
    'first-visit-and-account',
    'doors-open',
    'queue-lifecycle',
    'show-policies',
    'fair-priority-rotation',
    'round-robin-and-admission',
    'host-reorder-and-reconnection',
    'kiosk-patron-session',
    'favorites-and-edge-cases',
    'songbook-catalog-management',
    'songbook-import-management',
    'account-privacy',
]
const EXPECTED_PAGES = ['index', ...REFERENCE_SLUGS, ...WALKTHROUGH_SLUGS]
const EXPECTED_SITEMAP = [
    `${ORIGIN}/`,
    `${ORIGIN}/why`,
    `${ORIGIN}/docs/help/`,
    ...[...REFERENCE_SLUGS, ...WALKTHROUGH_SLUGS].map((slug) => `${ORIGIN}/docs/help/${slug}.html`),
]

const { entries, files } = generateHelpCenter(PUBLIC_DIR)
const sitemapLocs = [...files.get('sitemap.xml').matchAll(/<loc>(.+?)<\/loc>/g)].map((m) => m[1])
const htmlFiles = [...files.keys()].filter((name) => name.endsWith('.html'))

function tempPublicDir(t) {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'micup-help-'))
    t.after(() => fs.rmSync(dir, { recursive: true, force: true }))
    fs.mkdirSync(path.join(dir, 'docs/help'), { recursive: true })
    return dir
}

describe('Help Center build-time generation (no Playwright)', () => {
    it('renders every page, the shared assets, and sitemap.xml from the committed manifest alone', () => {
        assert.deepEqual(
            htmlFiles.sort(),
            EXPECTED_PAGES.map((slug) => `docs/help/${slug}.html`).sort(),
        )
        assert.equal(htmlFiles.length, 23)
        assert.equal(entries.length, WALKTHROUGH_SLUGS.length)
        assert.equal(REFERENCE_PAGES.length, REFERENCE_SLUGS.length)
        for (const asset of ['walkthrough.css', 'walkthrough.js']) assert.ok(files.get(`docs/help/${asset}`).length > 1000, asset)
    })

    it('does not depend on Playwright or a browser anywhere in the generator', () => {
        const sources = fs.readdirSync(HERE).filter((f) => f.endsWith('.js') && !f.endsWith('.test.js'))
        for (const file of sources) {
            const text = fs.readFileSync(path.join(HERE, file), 'utf8')
            assert.doesNotMatch(text, /^import .*['"](?:playwright|puppeteer)[^'"]*['"]/im, file)
            assert.doesNotMatch(text, /require\(|import\(['"](?:playwright|puppeteer)/i, file)
        }
        const pkg = JSON.parse(fs.readFileSync(path.resolve(HERE, '../../package.json'), 'utf8'))
        assert.ok(!JSON.stringify(pkg).match(/playwright/i))
    })

    it('keeps the 25 sitemap URLs identical to the Help Center URLs plus / and /why', () => {
        assert.equal(sitemapLocs.length, 25)
        assert.deepEqual(sitemapLocs, EXPECTED_SITEMAP)
        assert.equal(new Set(sitemapLocs).size, sitemapLocs.length)
        assert.ok(!sitemapLocs.some((loc) => loc.endsWith('/index.html')))
        assert.match(files.get('sitemap.xml'), /^<\?xml version="1\.0" encoding="UTF-8"\?>\n<urlset xmlns=/)
    })

    it('gives every page a unique title and a canonical URL that is listed in the sitemap', () => {
        const titles = new Set()
        const canonicals = new Set()
        for (const file of htmlFiles) {
            const html = files.get(file)
            titles.add(/<title>([^<]+)<\/title>/.exec(html)[1])
            const canonical = /<link rel="canonical" href="([^"]+)"/.exec(html)[1]
            canonicals.add(canonical)
            assert.ok(sitemapLocs.includes(canonical), `${file}: ${canonical}`)
            assert.match(html, /<meta property="og:url" content="[^"]+"/, file)
            assert.ok(html.includes(`<meta property="og:url" content="${canonical}" />`), file)
            assert.ok(!html.includes('./index.html'), `${file} links ./index.html`)
        }
        assert.equal(titles.size, 23)
        assert.equal(canonicals.size, 23)
        assert.ok(canonicals.has(`${ORIGIN}/docs/help/`))
    })

    it('passes SEO and local link/asset validation with no problems', () => {
        assert.deepEqual(validateHelpCenter({ files, publicDir: PUBLIC_DIR }), [])
    })

    it('references only screenshots that are committed, and uses them in the walkthrough pages', () => {
        const shots = referencedScreenshots(entries)
        assert.ok(shots.length >= 100)
        assert.deepEqual(findMissingScreenshots(entries, HELP_DIR), [])
        for (const entry of entries) {
            const html = files.get(`docs/help/${entry.slug}.html`)
            for (const step of entry.steps) {
                for (const shot of step.shots) assert.ok(html.includes(`src="${shot.file}"`), `${entry.slug}: ${shot.file}`)
            }
        }
    })

    it('fails generation when a referenced screenshot is missing', (t) => {
        const dir = tempPublicDir(t)
        const manifest = readManifestEntries(HELP_DIR).slice(0, 1)
        fs.writeFileSync(path.join(dir, 'docs/help/manifest.json'), JSON.stringify({ walkthroughs: manifest }))
        assert.throws(() => generateHelpCenter(dir), /missing screenshot[\s\S]*mise run docs:walkthroughs/)
    })
})

describe('Help Center validation', () => {
    const page = (head, body = '') => `<html><head>${head}</head><body>${body}</body></html>`
    const goodHead = (url) =>
        [
            '<title>A valid title</title>',
            '<meta name="description" content="A sufficiently long description." />',
            `<link rel="canonical" href="${url}" />`,
            '<meta property="og:title" content="A valid title" />',
            '<meta property="og:description" content="A sufficiently long description." />',
            `<meta property="og:url" content="${url}" />`,
            `<meta property="og:image" content="${ORIGIN}/og-image.png" />`,
            '<meta name="twitter:card" content="summary_large_image" />',
        ].join('')
    const url = `${ORIGIN}/docs/help/x.html`
    const sitemap = `<loc>${url}</loc>`

    it('accepts a sound page and resolves relative, root, and directory links', () => {
        const html = page(goodHead(url), '<a href="./">home</a><a href="/login">in</a><a href="#top">t</a><a href="https://x.test/">x</a>')
        const indexUrl = `${ORIGIN}/docs/help/`
        const files = new Map([
            ['docs/help/x.html', html],
            ['docs/help/index.html', page(goodHead(indexUrl))],
            ['sitemap.xml', `${sitemap}<loc>${indexUrl}</loc>`],
        ])
        assert.deepEqual(validateHelpCenter({ files, publicDir: PUBLIC_DIR }), [])
    })

    it('normalizes link targets against the page directory and ignores externals and anchors', () => {
        const html = '<a href="./a.html#s">1</a><img src="shots/b.webp"/><a href="/c.png?v=1">3</a><a href="//cdn.test/x">4</a><a href="mailto:a@b.c">5</a>'
        assert.deepEqual(localTargets(html, 'docs/help/x.html'), ['/docs/help/a.html', '/docs/help/shots/b.webp', '/c.png'])
    })

    it('reports missing SEO tags, broken links, bad JSON-LD, and stale committed copies', () => {
        const broken = page(
            '<title>Hi</title><script type="application/ld+json">{nope</script>',
            '<a href="./missing.html">x</a><img src="shots/none.webp"/>',
        )
        const files = new Map([['docs/help/x.html', broken], ['docs/help/manifest.json', ''], ['sitemap.xml', '']])
        const problems = validateHelpCenter({ files, publicDir: PUBLIC_DIR }).join('\n')
        for (const expected of [
            'missing or invalid title',
            'missing or invalid meta description',
            'missing or invalid canonical',
            'missing or invalid og:image',
            'missing or invalid twitter:card',
            'broken local reference /docs/help/missing.html',
            'broken local reference /docs/help/shots/none.webp',
            'invalid JSON-LD',
        ]) {
            assert.ok(problems.includes(expected), expected)
        }
        const stale = new Map([['docs/help/manifest.json', '']])
        assert.match(validateHelpCenter({ files: stale, publicDir: PUBLIC_DIR }).join('\n'), /must not be committed/)
    })
})

describe('helpCenterPlugin', () => {
    const configured = () => {
        const plugin = helpCenterPlugin()
        plugin.configResolved({ root: path.resolve(HERE, '../..'), publicDir: 'public' })
        return plugin
    }

    it('emits every generated file as a build asset at its site-root path', () => {
        const emitted = new Map()
        configured().generateBundle.call({ emitFile: (f) => emitted.set(f.fileName, f.source) })
        assert.deepEqual([...emitted.keys()].sort(), [...files.keys()].sort())
        assert.equal(emitted.get('sitemap.xml'), files.get('sitemap.xml'))
        assert.equal(emitted.get('docs/help/quickstart.html'), files.get('docs/help/quickstart.html'))
    })

    it('serves generated files in dev, including /docs/help/, and passes everything else through', async () => {
        let handler
        const mod = { generateHelpCenter: (dir) => generateHelpCenter(dir) }
        configured().configureServer({
            ssrLoadModule: async () => mod,
            middlewares: { use: (fn) => (handler = fn) },
        })
        const serve = async (url) => {
            const res = { headers: {}, setHeader(k, v) { this.headers[k] = v }, end(body) { this.body = body } }
            let passed = false
            await handler({ url }, res, (err) => {
                assert.equal(err, undefined)
                passed = true
            })
            return { res, passed }
        }
        const index = await serve('/docs/help/')
        assert.equal(index.res.body, files.get('docs/help/index.html'))
        assert.match(index.res.headers['Content-Type'], /^text\/html/)
        assert.match((await serve('/docs/help/walkthrough.css?v=1')).res.headers['Content-Type'], /^text\/css/)
        assert.match((await serve('/sitemap.xml')).res.headers['Content-Type'], /xml/)
        for (const passthrough of ['/docs/help/shots/doors-open/01.webp', '/docs/help/manifest.json', '/login', '/api/v1/x']) {
            assert.equal((await serve(passthrough)).passed, true, passthrough)
        }
    })
})
