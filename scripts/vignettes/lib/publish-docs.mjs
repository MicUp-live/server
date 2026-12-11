// Vignette -> Help Center publishing. Playwright owns the visuals only: this converts captured
// screenshots to WebP and records them (with step copy) in web/public/docs/help/manifest.json.
// The Help Center HTML and sitemap.xml are NOT written here; the web build generates them
// (web/scripts/help-center, `mise run web:build`).
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { findMissingScreenshots } from '../../../web/scripts/help-center/build.js'
import { readManifestEntries, writeManifestEntries } from '../../../web/scripts/help-center/manifest.js'
import { defaultDimensionsForRole, sanitizeDisplayUrl, selectPreviewShot } from '../../../web/scripts/help-center/render.js'

export function convertScreenshotToWebp(srcPng, destWebp) {
  fs.mkdirSync(path.dirname(destWebp), { recursive: true })
  try {
    execFileSync('convert', [srcPng, '-quality', '85', destWebp], { stdio: 'ignore' })
    return { ext: '.webp', path: destWebp }
  } catch {
    try {
      execFileSync('ffmpeg', ['-y', '-i', srcPng, '-c:v', 'libwebp', '-quality', '85', destWebp], {
        stdio: 'ignore',
      })
      return { ext: '.webp', path: destWebp }
    } catch {
      const pngDest = destWebp.replace(/\.webp$/, '.png')
      fs.copyFileSync(srcPng, pngDest)
      return { ext: '.png', path: pngDest }
    }
  }
}

function buildSanitizedSteps(beats = [], assetMap) {
  return beats.map((beat) => ({
    index: beat.index,
    slug: beat.slug,
    title: beat.title,
    notes: beat.notes,
    shots: (beat.shots || []).map((shot) => ({
      actorId: shot.actorId,
      label: shot.label,
      role: shot.role,
      authenticated: Boolean(shot.authenticated),
      url: sanitizeDisplayUrl(shot.url),
      width: shot.width || defaultDimensionsForRole(shot.role).width,
      height: shot.height || defaultDimensionsForRole(shot.role).height,
      file: assetMap.get(shot.file) || shot.file,
    })),
  }))
}

function buildManifestEntry({ slug, report, vignetteMeta, assetMap }) {
  const meta = { ...(report.meta || {}), ...(vignetteMeta || {}) }
  const steps = buildSanitizedSteps(report.beats || [], assetMap)
  const preview = selectPreviewShot(steps)
  return {
    slug,
    title: meta.title || slug,
    category: meta.category || 'Workflow Walkthrough',
    order: meta.order ?? 999,
    audience: meta.audience || 'All Users',
    docsSection: meta.docsSection || 'quickstart',
    summary: meta.summary || '',
    cast: meta.cast || [],
    stepCount: steps.length,
    previewImage: preview ? preview.file : '',
    previewWidth: preview?.width || 1440,
    previewHeight: preview?.height || 900,
    href: `/docs/help/${slug}.html`,
    steps,
  }
}

export function publishWalkthrough({ report, outDir, docsHelpDir, vignetteMeta = {} }) {
  fs.mkdirSync(docsHelpDir, { recursive: true })
  const slug = report.vignette
  const shotDir = path.join(docsHelpDir, 'shots', slug)
  fs.rmSync(shotDir, { recursive: true, force: true })
  fs.mkdirSync(shotDir, { recursive: true })

  const assetMap = new Map()
  for (const beat of report.beats || []) {
    for (const shot of beat.shots || []) {
      const srcPng = path.join(outDir, shot.file)
      if (!fs.existsSync(srcPng)) continue
      const baseName = path.basename(shot.file, path.extname(shot.file))
      const destWebp = path.join(shotDir, `${baseName}.webp`)
      const converted = convertScreenshotToWebp(srcPng, destWebp)
      const relAsset = `shots/${slug}/${path.basename(converted.path)}`
      assetMap.set(shot.file, relAsset)
    }
  }

  const entry = buildManifestEntry({ slug, report, vignetteMeta, assetMap })
  const others = readManifestEntries(docsHelpDir).filter((item) => item.slug !== slug)
  return writeManifestEntries(docsHelpDir, [...others, entry])
}

/** Re-sorts and re-normalizes manifest.json (preview shots, order) and fails if a screenshot file is missing. */
export function refreshPublishedManifest({ docsHelpDir }) {
  const entries = writeManifestEntries(docsHelpDir, readManifestEntries(docsHelpDir))
  const missing = findMissingScreenshots(entries, docsHelpDir)
  if (missing.length) throw new Error(`Help Center manifest references missing screenshots:\n  ${missing.join('\n  ')}`)
  return entries
}
