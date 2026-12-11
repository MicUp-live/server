// Build-time Help Center generation. Pure Node: renders every Help Center page, the shared
// walkthrough.css/js, and sitemap.xml from the committed manifest and reference-page sources.
// No Playwright or browser is involved; screenshots are only referenced, never captured.
import fs from 'node:fs'
import path from 'node:path'
import { readManifestEntries } from './manifest.js'
import { REFERENCE_PAGES } from './reference-pages.js'
import { getWalkthroughCss, getWalkthroughJs } from './styles.js'
import {
    HELP_ROOT_PATH,
    renderReferencePageHtml,
    renderSitemapXml,
    renderWalkthroughHtml,
    renderWalkthroughIndexHtml,
} from './render.js'

/** Site-root-relative directory that holds every Help Center file (`docs/help`). */
export const HELP_OUT_DIR = HELP_ROOT_PATH.replace(/^\/|\/$/g, '')
export const SITEMAP_FILE = 'sitemap.xml'

function neighbours(items, index) {
    const pick = (item) => (item ? { slug: item.slug, title: item.title } : null)
    return { prev: pick(items[index - 1]), next: pick(items[index + 1]) }
}

function walkthroughPage(entry, nav, entries) {
    const meta = {
        title: entry.title,
        category: entry.category,
        docsSection: entry.docsSection,
        summary: entry.summary,
        cast: entry.cast,
    }
    return renderWalkthroughHtml(
        { vignette: entry.slug, beats: entry.steps || [] },
        { mode: 'docs', meta, nav, allEntries: entries },
    )
}

/**
 * Renders the whole Help Center. Returns a Map of site-root-relative path -> file contents:
 * 23 HTML pages (index + reference guides + walkthroughs), walkthrough.css/js, and sitemap.xml.
 */
export function renderHelpCenterFiles(entries) {
    const files = new Map()
    const put = (name, content) => files.set(`${HELP_OUT_DIR}/${name}`, content)

    entries.forEach((entry, i) => put(`${entry.slug}.html`, walkthroughPage(entry, neighbours(entries, i), entries)))
    REFERENCE_PAGES.forEach((page, i) =>
        put(`${page.slug}.html`, renderReferencePageHtml(page, entries, neighbours(REFERENCE_PAGES, i))),
    )
    put('index.html', renderWalkthroughIndexHtml(entries))
    put('walkthrough.css', getWalkthroughCss())
    put('walkthrough.js', getWalkthroughJs())
    files.set(SITEMAP_FILE, renderSitemapXml(entries))
    return files
}

/** Every screenshot a walkthrough step references, as paths relative to the help directory. */
export function referencedScreenshots(entries) {
    const files = new Set()
    for (const entry of entries) {
        if (entry.previewImage) files.add(entry.previewImage)
        for (const step of entry.steps || []) for (const shot of step.shots || []) files.add(shot.file)
    }
    return [...files].sort((a, b) => a.localeCompare(b))
}

export function findMissingScreenshots(entries, helpDir) {
    return referencedScreenshots(entries).filter((file) => !fs.existsSync(path.join(helpDir, file)))
}

/**
 * Reads the committed manifest from `<publicDir>/docs/help` and renders the Help Center.
 * Throws when a referenced screenshot is missing: only the Playwright runner can create those.
 */
export function generateHelpCenter(publicDir) {
    const helpDir = path.join(publicDir, HELP_OUT_DIR)
    const entries = readManifestEntries(helpDir)
    const missing = findMissingScreenshots(entries, helpDir)
    if (missing.length) {
        throw new Error(
            `Help Center references ${missing.length} missing screenshot(s) under ${helpDir}:\n  ${missing.join('\n  ')}\n` +
                'Re-capture them with `mise run docs:walkthroughs` (Playwright).',
        )
    }
    return { entries, files: renderHelpCenterFiles(entries) }
}
