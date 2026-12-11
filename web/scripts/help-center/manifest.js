// Help Center manifest: the committed record of every walkthrough's steps and screenshot files.
// The Playwright vignette runner is the only writer (scripts/vignettes/lib/publish-docs.mjs);
// the web build only reads it.
import fs from 'node:fs'
import path from 'node:path'
import { selectPreviewShot } from './render.js'

export const MANIFEST_FILE = 'manifest.json'

function orderOf(entry) {
    return entry.order ?? 999
}

function withPreview(entry) {
    const preview = selectPreviewShot(entry.steps || [])
    return {
        ...entry,
        previewImage: preview ? preview.file : entry.previewImage || '',
        previewWidth: preview?.width || entry.previewWidth || 1440,
        previewHeight: preview?.height || entry.previewHeight || 900,
    }
}

/** Sorts walkthroughs by `order` and recomputes each card's preview shot from its steps. */
export function normalizeEntries(walkthroughs = []) {
    return [...walkthroughs].sort((a, b) => orderOf(a) - orderOf(b)).map(withPreview)
}

export function manifestPath(helpDir) {
    return path.join(helpDir, MANIFEST_FILE)
}

/** Returns the normalized walkthrough entries, or [] when no manifest has been published yet. */
export function readManifestEntries(helpDir) {
    const file = manifestPath(helpDir)
    if (!fs.existsSync(file)) return []
    const manifest = JSON.parse(fs.readFileSync(file, 'utf8'))
    return normalizeEntries(manifest.walkthroughs)
}

export function writeManifestEntries(helpDir, walkthroughs) {
    const entries = normalizeEntries(walkthroughs)
    fs.writeFileSync(manifestPath(helpDir), JSON.stringify({ walkthroughs: entries }, null, 2) + '\n')
    return entries
}
