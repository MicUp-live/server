#!/usr/bin/env node
// Renders scripts/seo/og-image.html to web/public/og-image.png (1200x630) with the
// self-hosted brand fonts. Reuses the Playwright Chromium from scripts/vignettes.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { createRequire } from 'node:module'

const here = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(here, '..', '..')
const require = createRequire(path.join(root, 'scripts', 'vignettes', 'package.json'))
const { chromium } = require('playwright-core')

const fontsCss = fs
  .readFileSync(path.join(root, 'web', 'src', 'styles', 'fonts.css'), 'utf8')
  .replaceAll("url('/fonts/", `url('${pathToFileURL(path.join(root, 'web', 'public', 'fonts')).href}/`)
const html = fs.readFileSync(path.join(here, 'og-image.html'), 'utf8').replace('/*__FONTS__*/', fontsCss)
const tmp = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'micup-og-')), 'og.html')
fs.writeFileSync(tmp, html)

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined, args: ['--allow-file-access-from-files'] })
try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1 })
  await page.goto(pathToFileURL(tmp).href)
  await page.evaluate(() => document.fonts.ready)
  const out = path.join(root, 'web', 'public', 'og-image.png')
  await page.screenshot({ path: out, clip: { x: 0, y: 0, width: 1200, height: 630 } })
  console.log(`wrote ${path.relative(root, out)}`)
} finally {
  await browser.close()
  fs.rmSync(path.dirname(tmp), { recursive: true, force: true })
}
