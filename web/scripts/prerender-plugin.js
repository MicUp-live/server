import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { build } from 'vite'
import preact from '@preact/preset-vite'
import { applyPageHead, injectBody } from './prerender-html.js'

async function renderPages(root) {
    const ssrDir = fs.mkdtempSync(path.join(os.tmpdir(), 'micup-prerender-'))
    try {
        await build({
            root,
            configFile: false,
            logLevel: 'warn',
            plugins: [preact()],
            ssr: { noExternal: true },
            build: {
                ssr: 'src/prerender.jsx',
                outDir: ssrDir,
                emptyOutDir: true,
                minify: false,
                copyPublicDir: false,
                rollupOptions: { output: { entryFileNames: 'prerender.mjs' } },
            },
        })
        const mod = await import(pathToFileURL(path.join(ssrDir, 'prerender.mjs')).href)
        return Object.fromEntries(mod.PRERENDER_PATHS.map((p) => [p, mod.renderPublicPage(p)]))
    } finally {
        fs.rmSync(ssrDir, { recursive: true, force: true })
    }
}

/**
 * Vite plugin: after the client build, renders the public routes to static HTML with
 * preact-render-to-string (no browser involved).
 *
 *   dist/index.html       untouched SPA shell, the fallback for every client route
 *   dist/home/index.html  prerendered `/` (served by the CloudFront function)
 *   dist/why/index.html   prerendered `/why` with its own title/description/canonical
 *
 * The SSR bundle is built into the OS temp dir and removed, so dist/ only gets static HTML.
 */
export function prerenderPlugin({ siteOrigin = 'https://micup.live' } = {}) {
    let config
    return {
        name: 'micup-prerender',
        apply: 'build',
        configResolved(resolved) {
            config = resolved
        },
        closeBundle: {
            order: 'post',
            async handler() {
                if (config.build.ssr) return
                const outDir = path.resolve(config.root, config.build.outDir)
                const shell = fs.readFileSync(path.join(outDir, 'index.html'), 'utf8')
                const { PRERENDERED_PAGE_META } = await import(pathToFileURL(path.join(config.root, 'src/utils/seo.js')).href)
                const bodies = await renderPages(config.root)

                const targets = { '/': 'home/index.html', '/why': 'why/index.html' }
                for (const [route, file] of Object.entries(targets)) {
                    let html = shell
                    const meta = PRERENDERED_PAGE_META[route]
                    if (meta) html = applyPageHead(html, { ...meta, url: `${siteOrigin}${route}` })
                    html = injectBody(html, bodies[route])
                    const target = path.join(outDir, file)
                    fs.mkdirSync(path.dirname(target), { recursive: true })
                    fs.writeFileSync(target, html)
                }
            },
        },
    }
}
