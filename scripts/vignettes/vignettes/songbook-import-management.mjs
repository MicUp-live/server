/**
 * Scene: A host loads a catalog from a CSV export and later replaces it.
 *
 * User stories
 * - As a host, I want to preview a CSV import so that I can check the columns before anything changes.
 * - As a host, I want additive imports to keep my existing songs so that I can top up my catalog.
 * - As a host, I want a warning I can cancel before a replacement import so that I don't wipe my catalog by mistake.
 * - As a host, I want a confirmed replacement to publish the new catalog so that singers see the current list.
 *
 * Users: the bootstrapped vignette host; the book is deleted at the end.
 */
import assert from 'node:assert/strict'
import { makeCast } from '../lib/cast.mjs'
import {
  createSongbookViaUI,
  ensureHostLoggedIn,
  hostDeleteSongbookViaApi,
} from '../lib/micup.mjs'

export const name = 'songbook-import-management'
export const meta = {
  title: 'Importing, Topping Up & Replacing a Catalog from CSV',
  category: 'Host Operations',
  order: 11,
  audience: 'Hosts (KJs)',
  docsSection: 'catalogs',
  summary:
    'Walk through KJ Trent previewing a CSV import, running an additive update that keeps existing songs, cancelling a risky replacement warning, and confirming a full catalog replacement.',
  cast: makeCast(['trent']),
}

async function uploadCsv(page, card, filename, content, expectedRows) {
  await card.getByRole('button', { name: 'Assistant Sync' }).first().click()
  await page.getByRole('button', { name: 'File Upload' }).click()
  await page.locator('input[type="file"][accept*=".csv"]').setInputFiles({
    name: filename,
    mimeType: 'text/csv',
    buffer: Buffer.from(content),
  })
  const preview = page.getByRole('region', { name: 'Parsed songs preview' })
  await preview.locator('tbody tr').nth(expectedRows - 1).waitFor()
  assert.equal(await preview.locator('tbody tr').count(), expectedRows)
  return preview
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const bookName = `Imported House Catalog (${Date.now().toString(36).slice(-4)})`
  let songbook
  const { page } = host

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    songbook = await createSongbookViaUI(host, bookName)
    let card = page.locator('.kj-songbook-card').filter({ hasText: bookName })
    const latestImport = new RegExp(`/songbooks/${songbook.id}/import-jobs/latest$`)
    const clearFirstJobLookup = runner.expectFailure({ actor: 'host', method: 'GET', status: 404, url: latestImport })
    const firstJobLookup = page.waitForResponse((response) =>
      response.request().method() === 'GET' && latestImport.test(response.url())
    )

    const basePreview = await uploadCsv(
      page,
      card,
      'house-catalog.csv',
      [
        'Artist,Title,Disc Code',
        'Prince,Purple Rain,SC8100-01',
        'Aretha Franklin,Respect,SC8100-02',
        'Oasis,Wonderwall,SC8100-03',
      ].join('\n'),
      3
    )
    const noPriorJob = await firstJobLookup
    assert.equal(noPriorJob.status(), 404, 'A new songbook has no previous import job')
    assert.equal((await noPriorJob.text()).trim(), 'no import job')
    await basePreview.getByText('Purple Rain').waitFor()
    await runner.snap(
      'import-preview-reviewed',
      'Previewing parsed CSV tracks before uploading',
      'The Upload Assistant parses CSV columns in the browser and previews every row before anything is imported.',
      ['host']
    )
    clearFirstJobLookup()
    await page.getByRole('button', { name: 'Import 3 Songs' }).click()
    await card.getByText('3 songs').waitFor({ timeout: 60000 })

    const additivePreview = await uploadCsv(
      page,
      card,
      'new-releases.csv',
      [
        'Artist,Title,Disc Code',
        'a-ha,Take On Me,SC8200-01',
      ].join('\n'),
      1
    )
    await additivePreview.getByText('Take On Me').waitFor()
    const pruneMissing = page.getByRole('checkbox', { name: /Hide songs missing from this import/ })
    assert.equal(await pruneMissing.isChecked(), false, 'Additive sync is the default')
    await runner.snap(
      'additive-import-selected',
      'Topping up a catalog with additive import',
      'Leaving "Hide songs missing from this import" unchecked merges new songs into your existing songbook.',
      ['host']
    )
    await page.getByRole('button', { name: 'Import 1 Songs' }).click()
    card = page.locator('.kj-songbook-card').filter({ hasText: bookName })
    await card.getByText('4 songs').waitFor({ timeout: 60000 })

    await card.getByRole('button', { name: 'Manage Songs' }).click()
    for (const title of [
      'Purple Rain',
      'Respect',
      'Wonderwall',
      'Take On Me',
    ]) {
      await page.locator('.kj-sm-song-card').filter({ hasText: title }).waitFor()
    }
    assert.equal(await page.locator('.kj-sm-song-card').count(), 4)
    await runner.snap(
      'additive-import-preserves-catalog',
      'Additive import keeps all existing tracks',
      'All three original tracks stay in the songbook alongside Take On Me from the second CSV.',
      ['host']
    )

    await page.getByRole('button', { name: '← Back' }).click()
    card = page.locator('.kj-songbook-card').filter({ hasText: bookName })
    const replacementPreview = await uploadCsv(
      page,
      card,
      'replacement-catalog.csv',
      [
        'Artist,Title,Disc Code',
        'Billy Joel,Piano Man,SC9000-01',
      ].join('\n'),
      1
    )
    await replacementPreview.getByText('Piano Man').waitFor()
    await page.getByRole('checkbox', { name: /Hide songs missing from this import/ }).check()
    let uploadsStarted = 0
    const countUploads = (request) => {
      if (request.method() === 'POST' && request.url().endsWith(`/songbooks/${songbook.id}/import-uploads`)) {
        uploadsStarted++
      }
    }
    page.on('request', countUploads)
    const cancelDialog = page.waitForEvent('dialog')
    const cancelClick = page.getByRole('button', { name: 'Import 1 Songs' }).click()
    const warning = await cancelDialog
    assert.match(warning.message(), /importing 1 songs.*catalog currently has 4 songs/i)
    await warning.dismiss()
    await cancelClick
    assert.equal(uploadsStarted, 0, 'Canceling the warning does not dispatch an import')
    await replacementPreview.getByText('Piano Man').waitFor()
    await runner.snap(
      'replacement-import-cancelled',
      'Cancelling a replacement warning protects the catalog',
      'When a replacement file is smaller than the current book, cancelling the confirmation prompt leaves the preview open and changes nothing.',
      ['host']
    )

    const confirmDialog = page.waitForEvent('dialog')
    const confirmClick = page.getByRole('button', { name: 'Import 1 Songs' }).click()
    const confirmation = await confirmDialog
    assert.match(confirmation.message(), /importing 1 songs.*catalog currently has 4 songs/i)
    await confirmation.accept()
    await confirmClick
    page.off('request', countUploads)
    await card.getByText('1 song', { exact: true }).waitFor({ timeout: 60000 })
    await card.getByRole('button', { name: 'Manage Songs' }).click()
    await page.locator('.kj-sm-song-card').filter({ hasText: 'Piano Man' }).waitFor()
    assert.equal(await page.locator('.kj-sm-song-card').count(), 1)
    assert.equal(await page.locator('.kj-sm-song-card').filter({ hasText: 'Purple Rain' }).count(), 0)
    await runner.snap(
      'replacement-import-completed',
      'Confirming replacement publishes only the new catalog',
      'Once confirmed, the replacement import publishes Piano Man as the active catalog.',
      ['host']
    )
  } finally {
    if (songbook?.id) await hostDeleteSongbookViaApi(host, songbook.id)
  }
}
