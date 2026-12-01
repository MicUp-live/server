#!/usr/bin/env node
/**
 * Compares the screens the web app maintains with the screen matrix in
 * the TASKS.md screen matrix. Fails when a route or dialog component is missing from the
 * matrix, or when the matrix cites a vignette beat that does not exist.
 *
 * Usage: node scripts/vignettes/check-coverage.mjs
 */
import { readFileSync, readdirSync, existsSync } from 'node:fs'
import { dirname, join, basename } from 'node:path'
import { fileURLToPath } from 'node:url'

const HERE = dirname(fileURLToPath(import.meta.url))
const MATRIX_START = '<!-- screen-matrix:start -->'
const MATRIX_END = '<!-- screen-matrix:end -->'
const DIALOG_FILE = /(Modal|Splash|Picker)\.jsx$/
const STATUSES = new Set(['Shot', 'Walked', 'Partial', 'Manual', 'Alias'])

/** Route paths declared in app.jsx, in order. */
export function listRoutes(appSource) {
  return [...appSource.matchAll(/\bpath="([^"]+)"/g)].map((m) => m[1])
}

/** Dialog-like component names (…Modal, …Splash, …Picker) under a source tree. */
export function listDialogComponents(dir) {
  const found = []
  const walk = (d) => {
    for (const entry of readdirSync(d, { withFileTypes: true })) {
      const full = join(d, entry.name)
      if (entry.isDirectory()) walk(full)
      else if (DIALOG_FILE.test(entry.name)) found.push(basename(entry.name, '.jsx'))
    }
  }
  walk(dir)
  return found.sort((a, b) => a.localeCompare(b))
}

/** Beat slugs each vignette captures with runner.snap(). */
export function listBeats(vignettesDir) {
  const beats = new Map()
  for (const file of readdirSync(vignettesDir)) {
    if (!file.endsWith('.mjs')) continue
    const source = readFileSync(join(vignettesDir, file), 'utf8')
    const slugs = [...source.matchAll(/runner\.snap\(\s*['"`]([^'"`]+)['"`]/g)].map((m) => m[1])
    beats.set(basename(file, '.mjs'), new Set(slugs))
  }
  return beats
}

/** Rows of the screen matrix: { screen, targets, beats, status, line }. */
export function parseMatrix(markdown) {
  const start = markdown.indexOf(MATRIX_START)
  const end = markdown.indexOf(MATRIX_END)
  if (start < 0 || end < start) throw new Error(`TASKS.md is missing the ${MATRIX_START} … ${MATRIX_END} block`)
  const rows = []
  const lines = markdown.slice(start, end).split('\n')
  for (const [i, line] of lines.entries()) {
    if (!line.startsWith('|') || /^\|\s*-/.test(line) || /^\|\s*Screen\b/.test(line)) continue
    const cells = line.split('|').slice(1, -1).map((c) => c.trim())
    if (cells.length < 4) continue
    const [screen, where, beatCell, statusCell] = cells
    if (!where && !beatCell && !statusCell) continue // section heading row
    rows.push({
      screen,
      targets: [...where.matchAll(/`([^`]+)`/g)].map((m) => m[1]),
      beats: [...beatCell.matchAll(/`([a-z0-9-]+)#([a-z0-9-]+)`/g)].map((m) => ({ vignette: m[1], beat: m[2] })),
      status: statusCell.split(/[\s:;,(]/)[0],
      line: i,
    })
  }
  return rows
}

function validateMatrixRow(row, beats, errors) {
  if (!STATUSES.has(row.status)) errors.push(`"${row.screen}": unknown status "${row.status}"`)
  if ((row.status === 'Shot' || row.status === 'Walked' || row.status === 'Partial') && row.beats.length === 0) {
    errors.push(`"${row.screen}": status ${row.status} needs at least one vignette#beat`)
  }
  for (const { vignette, beat } of row.beats) {
    if (!beats.has(vignette)) errors.push(`"${row.screen}": unknown vignette ${vignette}`)
    else if (!beats.get(vignette).has(beat)) errors.push(`"${row.screen}": ${vignette} has no beat ${beat}`)
  }
}

export function checkCoverage({
  appSource,
  dialogComponents,
  beats,
  markdown,
}) {
  const rows = parseMatrix(markdown)
  const targets = new Set(rows.flatMap((r) => r.targets))
  const errors = []
  for (const route of listRoutes(appSource)) {
    if (!targets.has(route)) errors.push(`route ${route} is not in the screen matrix`)
  }
  for (const name of dialogComponents) {
    if (!targets.has(name)) errors.push(`dialog ${name} is not in the screen matrix`)
  }
  for (const row of rows) {
    validateMatrixRow(row, beats, errors)
  }
  return { errors, rows }
}

export function checkRepo(root = join(HERE, '..', '..')) {
  const webSrc = join(root, 'web', 'src')
  return checkCoverage({
    appSource: readFileSync(join(webSrc, 'app.jsx'), 'utf8'),
    dialogComponents: listDialogComponents(webSrc),
    beats: listBeats(join(HERE, 'vignettes')),
    markdown: readFileSync(join(root, 'TASKS.md'), 'utf8'),
  })
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  if (!existsSync(join(HERE, '..', '..', 'web', 'src', 'app.jsx'))) {
    console.error('web/src/app.jsx not found; run from the repository checkout.')
    process.exit(2)
  }
  const { errors, rows } = checkRepo()
  const counts = rows.reduce((acc, r) => ({ ...acc, [r.status]: (acc[r.status] || 0) + 1 }), {})
  console.log(`Screen matrix: ${rows.length} rows (${Object.entries(counts).map(([k, v]) => `${k} ${v}`).join(', ')})`)
  if (errors.length) {
    for (const e of errors) console.error(`  ✗ ${e}`)
    process.exit(1)
  }
  console.log('  ✓ every route and dialog is mapped, and every cited beat exists')
}
