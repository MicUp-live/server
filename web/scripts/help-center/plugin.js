import path from 'node:path'
import { generateHelpCenter } from './build.js'
import { validateHelpCenter } from './validate.js'

const GENERATOR_MODULE = '/scripts/help-center/build.js'

function generateOrThrow(publicDir) {
    const { files } = generateHelpCenter(publicDir)
    const problems = validateHelpCenter({ files, publicDir })
    if (problems.length) throw new Error(`Help Center validation failed:\n  ${problems.join('\n  ')}`)
    return files
}

const CONTENT_TYPES = { '.html': 'text/html; charset=utf-8', '.css': 'text/css; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.xml': 'application/xml; charset=utf-8' }

function servedFileName(url = '') {
    const pathname = url.split('?')[0]
    return pathname === '/docs/help/' ? 'docs/help/index.html' : pathname.replace(/^\//, '')
}

/**
 * Vite plugin that owns the Help Center and sitemap.xml as generated output (nothing is committed):
 *
 *   build  every Help Center page, walkthrough.css/js, and sitemap.xml are emitted into dist/ as
 *          assets, and the build fails on a missing screenshot or broken local link.
 *   dev    the same files are rendered on demand by middleware (templates hot-reload through
 *          ssrLoadModule, manifest edits show on refresh).
 *
 * Screenshots (docs/help/shots/**) and manifest.json stay committed in public/; only the Playwright
 * vignette runner changes them. No browser is needed to build or serve the Help Center.
 */
export function helpCenterPlugin() {
    let publicDir
    return {
        name: 'micup-help-center',
        configResolved(config) {
            publicDir = path.resolve(config.root, config.publicDir || 'public')
        },
        generateBundle() {
            if (this.environment?.config?.build?.ssr) return
            for (const [fileName, source] of generateOrThrow(publicDir)) {
                this.emitFile({ type: 'asset', fileName, source })
            }
        },
        configureServer(server) {
            server.middlewares.use(async (req, res, next) => {
                const fileName = servedFileName(req.url)
                if (!fileName.startsWith('docs/help/') && fileName !== 'sitemap.xml') return next()
                try {
                    const mod = await server.ssrLoadModule(GENERATOR_MODULE)
                    const content = mod.generateHelpCenter(publicDir).files.get(fileName)
                    if (content === undefined) return next()
                    res.setHeader('Content-Type', CONTENT_TYPES[path.extname(fileName)])
                    res.end(content)
                } catch (err) {
                    next(err)
                }
            })
        },
    }
}
