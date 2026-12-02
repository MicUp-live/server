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
import { makeCast } from '../lib/cast.mjs'
import {
  createSongbookViaUI,
  ensureHostLoggedIn,
  hostDeleteSongbookViaApi,
} from '../lib/micup.mjs'

export const name = 'songbook-catalog-management'
export const meta = {
  title: 'Creating, Editing, Publishing & Sharing a Songbook',
  category: 'Host Operations',
  order: 10,
  audience: 'Hosts (KJs)',
  docsSection: 'catalogs',
  summary:
    'Follow KJ Trent as he builds a songbook, sets a custom share code, prints a QR poster, edits and exports tracks to CSV, shares with Alice, manages collaborator invites, and retires an old book.',
  cast: makeCast([
    'trent',
    { key: 'alice', role: 'Singer with Share Link', description: 'Browses the public songbook via its custom share link before a show starts.' },
    { key: 'eve', role: 'Invitee with Expired Link', description: 'Opens a cancelled collaborator invitation link to see the clear error screen.' },
  ]),
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const browser = await runner.addActor('browser', { label: 'Alice · Share Link Phone', role: 'mobile' })
  const invitee = await runner.addActor('invitee', { label: 'Eve · Invitee Phone', role: 'mobile' })
  let deletedViaUi = false
  const shortTag = Date.now().toString(36).slice(-4)
  const bookName = `Neon Lounge House Book (${shortTag})`
  const updatedName = `Neon Lounge Master Book (${shortTag})`
  let songbook
  const { page } = host

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    songbook = await createSongbookViaUI(host, bookName)
    assert.ok(songbook.id, 'Created songbook has an id')
    await runner.snap(
      'songbook-created',
      'Trent creates a new songbook',
      'The new book appears in Your Songbooks ready for songs, details, and sharing settings.',
      ['host']
    )

    let card = page.locator('.kj-songbook-card').filter({ hasText: bookName })
    await card.getByRole('button', { name: `More actions for ${bookName}` }).click()
    await page.getByRole('button', { name: 'Edit Details' }).click()
    const editInputs = page.locator('.kj-songbook-card input')
    await editInputs.nth(0).fill(updatedName)
    const slug = `neon-lounge-${shortTag}`
    await editInputs.nth(1).fill(slug)
    await page.getByRole('button', { name: 'Save Changes' }).click()
    card = page.locator('.kj-songbook-card').filter({ hasText: updatedName })
    await card.getByText(/^CODE:/).waitFor()
    await runner.snap(
      'songbook-details-updated',
      'Renaming the book and setting a custom share code',
      'Assigning a memorable code gives singers a short /book/neon-lounge-... link they can bookmark.',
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
      'Downloading a printable QR code for the songbook',
      'Public books include a share link, preview button, and downloadable QR code for table tents or flyers.',
      ['host']
    )
    await qrDialog.getByRole('button', { name: 'Close QR code dialog' }).click()
    await qrDialog.waitFor({ state: 'hidden' })

    await card.getByRole('button', { name: 'Manage Songs' }).click()
    await page.getByText('No songs in this songbook yet.').waitFor()
    await page.getByPlaceholder('Artist * (e.g. Queen)').fill('Prince')
    await page.getByPlaceholder('Title * (e.g. Bohemian Rhapsody)').fill('Purple Rain')
    await page.getByPlaceholder('Disc / Code (e.g. SC8100-01)').fill('SC8100-01')
    await page.getByRole('button', { name: /\+ Add Song/ }).click()
    let firstTrack = page.locator('.kj-sm-song-card').filter({ hasText: 'Purple Rain' })
    await firstTrack.waitFor()

    await page.getByPlaceholder('Artist * (e.g. Queen)').fill('Oasis')
    await page.getByPlaceholder('Title * (e.g. Bohemian Rhapsody)').fill('Wonderwall')
    await page.getByRole('button', { name: /\+ Add Song/ }).click()
    const secondTrack = page.locator('.kj-sm-song-card').filter({ hasText: 'Wonderwall' })
    await secondTrack.waitFor()

    await firstTrack.getByRole('button', { name: 'Edit' }).click()
    const editDialog = page.getByRole('dialog', { name: 'Edit Song' })
    await editDialog.getByLabel('Title *').fill('Purple Rain (Live)')
    await editDialog.getByLabel('Disc / Code').fill('SC8100-02')
    await runner.snap(
      'edit-song-dialog',
      'Editing a track\'s title and disc code',
      'Trent opens Edit Song on Purple Rain to update its title and disc code before saving.',
      ['host']
    )
    await editDialog.getByRole('button', { name: 'Save Changes' }).click()
    firstTrack = page.locator('.kj-sm-song-card').filter({ hasText: 'Purple Rain (Live)' })
    await firstTrack.waitFor()

    page.once('dialog', (dialog) => dialog.accept())
    await secondTrack.getByRole('button', { name: 'Delete Wonderwall' }).click()
    await secondTrack.waitFor({ state: 'detached' })

    const [download] = await Promise.all([
      page.waitForEvent('download'),
      page.getByRole('button', { name: /Export CSV/ }).click(),
    ])
    assert.match(download.suggestedFilename(), /_catalog\.csv$/)
    const csvPath = await download.path()
    assert.ok(csvPath, 'CSV export download completed')
    const csv = await fs.readFile(csvPath, 'utf8')
    assert.match(csv, /Purple Rain \(Live\)/)
    assert.doesNotMatch(csv, /Wonderwall/)
    await runner.snap(
      'songbook-catalog-managed',
      'Adding, editing, deleting, and exporting songs to CSV',
      'Manage Songs lets Trent maintain individual tracks and download a clean CSV backup at any time.',
      ['host']
    )

    await page.getByRole('button', { name: '← Back' }).click()
    card = page.locator('.kj-songbook-card').filter({ hasText: updatedName })
    await card.waitFor()

    await browser.page.goto(`/book/${encodeURIComponent(slug)}`, { waitUntil: 'domcontentloaded' })
    const bookSearch = browser.page.locator('input[placeholder*="anthem" i]').first()
    await bookSearch.waitFor({ timeout: 20000 })
    await bookSearch.fill('Purple')
    await browser.page.getByText('Purple Rain (Live)').first().waitFor({ timeout: 20000 })
    await browser.page.waitForTimeout(400)
    await runner.snap(
      'public-book-browsed',
      'Alice searches the public songbook from her phone',
      'Anyone with the share link can search the published catalog anytime—no account or live show required.',
      ['browser']
    )
    await card.getByRole('button', { name: `More actions for ${updatedName}` }).click()
    await page.getByRole('button', { name: 'Make Private' }).click()
    await card.getByText('○ Private').waitFor()
    await runner.snap(
      'songbook-privacy-managed',
      'Switching a songbook back to Private',
      'Hosts can toggle a book between Public and Private whenever they want to control who sees the catalog.',
      ['host']
    )

    await card.getByRole('button', { name: 'Manage Access' }).click()
    const accessDialog = page.getByRole('dialog', { name: updatedName })
    const inviteEmail = `bob+collab-${shortTag}@example.test`
    await accessDialog.getByLabel('Recipient email address').fill(inviteEmail)
    await accessDialog.getByRole('checkbox', { name: /Edit catalog/ }).check()
    await accessDialog.getByRole('button', { name: 'Send invitation' }).click()
    await accessDialog.getByText(inviteEmail).waitFor()
    await accessDialog.getByText(/Edit catalog · Host shows/).waitFor()
    await runner.snap(
      'songbook-collaborator-invited',
      'Inviting a co-host via Manage Access',
      'Pending collaborator invitations show the invited email and granted permissions (Edit catalog and Host shows).',
      ['host']
    )
    await accessDialog.getByRole('button', { name: 'Cancel', exact: true }).click()
    await accessDialog.getByText('No pending invitations.').waitFor()

    const clearInvite = runner.expectFailure({
      actor: 'invitee', method: 'GET', status: [400, 404, 410], url: /\/songbook-invitations\/preview/, alert: /invalid|canceled|used|not found/i,
    })
    await invitee.page.goto(`/invitations/accept?token=expired-invite-${shortTag}`, { waitUntil: 'domcontentloaded' })
    await invitee.page.getByRole('heading', { name: 'Songbook Invitation' }).waitFor()
    await invitee.page.locator('[role="alert"], .error-banner').first().waitFor({ timeout: 10000 })
    await runner.snap(
      'dead-invitation-link',
      'Opening a cancelled or expired invitation link',
      'When Eve opens a cancelled invite link, MicUp explains clearly that the link is no longer valid.',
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
      'Retiring and deleting an unused songbook',
      'After confirming deletion, the book is removed from Trent\'s library.',
      ['host']
    )
  } finally {
    if (songbook?.id && !deletedViaUi) await hostDeleteSongbookViaApi(host, songbook.id)
  }
}
