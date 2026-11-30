/**
 * Scene: a host builds and shares a songbook, then retires it.
 *
 * User stories
 * - As a host, I want to create, rename and give my songbook a short public code so that it is easy to share.
 * - As a host, I want to add, edit, remove and export songs so that my catalog matches my discs.
 * - As a host, I want a share link and a printable QR for a public songbook so that singers can browse before the show.
 * - As a singer with the share link, I want to browse the book without an account so that I can pick songs ahead of time.
 * - As a host, I want to make the book private again and manage collaborator invitations so that I control access.
 * - As an invitee holding a dead invitation link, I want a clear message so that I know to ask for a new one.
 * - As a host, I want to delete a songbook I no longer use so that my library stays tidy.
 *
 * Users: the bootstrapped vignette host and an anonymous browser; the book is deleted through the UI.
 */
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import {
  createSongbookViaUI,
  ensureHostLoggedIn,
  hostDeleteSongbookViaApi,
} from '../lib/micup.mjs'

export const name = 'songbook-catalog-management'

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Host (KJ Desktop)',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const browser = await runner.addActor('browser', { label: 'Singer with the share link (Mobile)', role: 'mobile' })
  const invitee = await runner.addActor('invitee', { label: 'Invitee with an old link (Mobile)', role: 'mobile' })
  let deletedViaUi = false
  const bookName = `Vignette Library ${Date.now()}`
  const updatedName = `${bookName} Updated`
  let songbook
  const { page } = host

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    songbook = await createSongbookViaUI(host, bookName)
    assert.ok(songbook.id, 'Created songbook has an id')
    await runner.snap(
      'songbook-created',
      'Host creates a songbook',
      'The new book appears in the host library before any catalog tracks are added.',
      ['host']
    )

    let card = page.locator('.kj-songbook-card').filter({ hasText: bookName })
    await card.getByRole('button', { name: `More actions for ${bookName}` }).click()
    await page.getByRole('button', { name: 'Edit Details' }).click()
    const editInputs = page.locator('.kj-songbook-card input')
    await editInputs.nth(0).fill(updatedName)
    const slug = `vignette-${Date.now()}`
    await editInputs.nth(1).fill(slug)
    await page.getByRole('button', { name: 'Save Changes' }).click()
    card = page.locator('.kj-songbook-card').filter({ hasText: updatedName })
    await card.getByText(/^CODE:/).waitFor()
    await runner.snap(
      'songbook-details-updated',
      'Host renames the book and assigns a public code',
      'The new name and custom slug are shown on the host songbook card.',
      ['host']
    )

    await card.getByRole('button', { name: `More actions for ${updatedName}` }).click()
    await page.getByRole('button', { name: 'Publish Songbook' }).click()
    await card.getByText('● Public').waitFor()

    await card.getByRole('button', { name: `More actions for ${updatedName}` }).click()
    await page.locator('.kj-action-item:visible').filter({ hasText: 'Download QR Code' }).first().click()
    const qrDialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: updatedName }) })
    await qrDialog.waitFor()
    await runner.snap(
      'songbook-share-qr',
      'Host opens the public book\'s QR code',
      'Published books get Copy Share Link, Download QR Code and Preview Public Book; the QR dialog is ready to print.',
      ['host']
    )
    await qrDialog.getByRole('button', { name: 'Close QR code dialog' }).click()
    await qrDialog.waitFor({ state: 'hidden' })

    await card.getByRole('button', { name: 'Manage Songs' }).click()
    await page.getByText('No songs in this songbook yet.').waitFor()
    await page.getByPlaceholder('Artist * (e.g. Queen)').fill('Vignette Artist')
    await page.getByPlaceholder('Title * (e.g. Bohemian Rhapsody)').fill('First Library Track')
    await page.getByPlaceholder('Disc / Code (e.g. SC8100-01)').fill('VIG-001')
    await page.getByRole('button', { name: /\+ Add Song/ }).click()
    let firstTrack = page.locator('.kj-sm-song-card').filter({ hasText: 'First Library Track' })
    await firstTrack.waitFor()

    await page.getByPlaceholder('Artist * (e.g. Queen)').fill('Second Vignette Artist')
    await page.getByPlaceholder('Title * (e.g. Bohemian Rhapsody)').fill('Second Library Track')
    await page.getByRole('button', { name: /\+ Add Song/ }).click()
    const secondTrack = page.locator('.kj-sm-song-card').filter({ hasText: 'Second Library Track' })
    await secondTrack.waitFor()

    await firstTrack.getByRole('button', { name: 'Edit' }).click()
    const editDialog = page.getByRole('dialog', { name: 'Edit Song' })
    await editDialog.getByLabel('Title *').fill('Edited Library Track')
    await editDialog.getByLabel('Disc / Code').fill('VIG-001-EDIT')
    await runner.snap(
      'edit-song-dialog',
      'Owner corrects a track',
      'Edit Song with the new title and disc code, before saving.',
      ['host']
    )
    await editDialog.getByRole('button', { name: 'Save Changes' }).click()
    firstTrack = page.locator('.kj-sm-song-card').filter({ hasText: 'Edited Library Track' })
    await firstTrack.waitFor()

    page.once('dialog', (dialog) => dialog.accept())
    await secondTrack.getByRole('button', { name: 'Delete Second Library Track' }).click()
    await secondTrack.waitFor({ state: 'detached' })

    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByRole('button', { name: /Export CSV/ }).click(),
    ])
    assert.match(download.suggestedFilename(), /_catalog\.csv$/)
    const csvPath = await download.path()
    assert.ok(csvPath, 'CSV export download completed')
    const csv = await fs.readFile(csvPath, 'utf8')
    assert.match(csv, /Edited Library Track/)
    assert.doesNotMatch(csv, /Second Library Track/)
    await runner.snap(
      'songbook-catalog-managed',
      'Host adds, edits, removes, and exports catalog tracks',
      'The manager and CSV export contain the edited track and omit the deleted track.',
      ['host']
    )

    await page.getByRole('button', { name: '← Back' }).click()
    card = page.locator('.kj-songbook-card').filter({ hasText: updatedName })
    await card.waitFor()

    await browser.page.goto(`/book/${encodeURIComponent(slug)}`, { waitUntil: 'domcontentloaded' })
    const bookSearch = browser.page.locator('input[placeholder*="anthem" i]').first()
    await bookSearch.waitFor({ timeout: 20000 })
    await bookSearch.fill('Edited')
    await browser.page.getByText('Edited Library Track').first().waitFor({ timeout: 20000 })
    await browser.page.waitForTimeout(400)
    await runner.snap(
      'public-book-browsed',
      'A singer browses the public book from its share link',
      'The /book/<code> page finds the edited track by search, with no account and no live show yet.',
      ['browser']
    )
    await card.getByRole('button', { name: `More actions for ${updatedName}` }).click()
    await page.getByRole('button', { name: 'Make Private' }).click()
    await card.getByText('○ Private').waitFor()
    await runner.snap(
      'songbook-privacy-managed',
      'Host makes the songbook private again',
      'The library reflects the updated publication visibility after catalog edits.',
      ['host']
    )

    await card.getByRole('button', { name: 'Manage Access' }).click()
    const accessDialog = page.getByRole('dialog', { name: updatedName })
    const inviteEmail = `vignette-${Date.now()}@example.test`
    await accessDialog.getByLabel('Recipient email address').fill(inviteEmail)
    await accessDialog.getByRole('checkbox', { name: /Edit catalog/ }).check()
    await accessDialog.getByRole('button', { name: 'Send invitation' }).click()
    await accessDialog.getByText(inviteEmail).waitFor()
    await accessDialog.getByText(/Edit catalog · Host shows/).waitFor()
    await runner.snap(
      'songbook-collaborator-invited',
      'Owner reviews a pending collaborator invitation',
      'The pending invite displays its recipient and catalog-edit/hosting permissions.',
      ['host']
    )
    await accessDialog.getByRole('button', { name: 'Cancel', exact: true }).click()
    await accessDialog.getByText('No pending invitations.').waitFor()

    const clearInvite = runner.expectFailure({
      actor: 'invitee', method: 'GET', status: [400, 404, 410], url: /\/songbook-invitations\/preview/, alert: /invalid|canceled|used|not found/i,
    })
    await invitee.page.goto(`/invitations/accept?token=vignette-dead-link-${Date.now()}`, { waitUntil: 'domcontentloaded' })
    await invitee.page.getByRole('heading', { name: 'Songbook Invitation' }).waitFor()
    await invitee.page.locator('[role="alert"], .error-banner').first().waitFor({ timeout: 10000 })
    await runner.snap(
      'dead-invitation-link',
      'An invitee opens a dead invitation link',
      'Songbook Invitation explains the link is invalid, canceled or used. The failed preview request is provoked on purpose.',
      ['invitee']
    )
    clearInvite()

    await page.keyboard.press('Escape')
    await page.goto('/kj/songbooks', { waitUntil: 'domcontentloaded' })
    card = page.locator('.kj-songbook-card').filter({ hasText: updatedName })
    await card.getByRole('button', { name: `More actions for ${updatedName}` }).click()
    page.once('dialog', (dialog) => dialog.accept())
    const deleteResponse = page.waitForResponse(
      (res) => res.url().endsWith(`/api/v1/songbooks/${songbook.id}`) && res.request().method() === 'DELETE'
    )
    await page.locator('.kj-action-item:visible').filter({ hasText: 'Delete Songbook' }).first().click()
    assert.ok((await deleteResponse).ok(), 'Songbook deleted from the library')
    deletedViaUi = true
    await card.waitFor({ state: 'detached', timeout: 10000 })
    await runner.snap(
      'songbook-deleted',
      'Host deletes the songbook',
      'After the browser confirmation the book leaves the library and a success message shows.',
      ['host']
    )
  } finally {
    if (songbook?.id && !deletedViaUi) await hostDeleteSongbookViaApi(host, songbook.id)
  }
}
